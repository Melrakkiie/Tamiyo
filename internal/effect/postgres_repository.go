package effect

import (
	"context"
	"fmt"

	"github.com/jmoiron/sqlx"
	"github.com/lib/pq"
)

type PostgresRepository struct {
	db *sqlx.DB
}

func NewPostgresRepository(db *sqlx.DB) *PostgresRepository {
	return &PostgresRepository{db: db}
}

func (r *PostgresRepository) Loaded(ctx context.Context) (bool, error) {
	var loaded bool
	err := r.db.GetContext(ctx, &loaded, `SELECT EXISTS (SELECT 1 FROM tamiyo.tagger_tags)`)
	return loaded, err
}

func (r *PostgresRepository) CardTags(ctx context.Context, oracleID string) ([]Tag, error) {
	var rows []struct {
		ID        string         `db:"id"`
		Slug      string         `db:"slug"`
		Label     string         `db:"label"`
		ParentIDs pq.StringArray `db:"parent_ids"`
		CardCount int            `db:"card_count"`
		Direct    bool           `db:"direct"`
	}
	// UNION drops the tags already reached, so a cycle ends the recursion.
	err := r.db.SelectContext(ctx, &rows, `
		WITH RECURSIVE card AS (
			SELECT tag_id AS id FROM tamiyo.tagger_taggings WHERE oracle_id = $1
			UNION
			SELECT p.parent_id FROM card JOIN tamiyo.tagger_tag_parents p ON p.tag_id = card.id
		)
		SELECT t.id, t.slug, t.label, t.card_count,
			ARRAY(SELECT p.parent_id::text FROM tamiyo.tagger_tag_parents p WHERE p.tag_id = t.id) AS parent_ids,
			EXISTS (SELECT 1 FROM tamiyo.tagger_taggings g WHERE g.oracle_id = $1 AND g.tag_id = t.id) AS direct
		FROM card JOIN tamiyo.tagger_tags t ON t.id = card.id`, oracleID)
	if err != nil {
		return nil, fmt.Errorf("reading card tags: %w", err)
	}
	tags := make([]Tag, len(rows))
	for i, row := range rows {
		tags[i] = Tag{ID: row.ID, Slug: row.Slug, Label: row.Label, ParentIDs: row.ParentIDs, CardCount: row.CardCount, Direct: row.Direct}
	}
	return tags, nil
}

func (r *PostgresRepository) Replace(ctx context.Context, tags []Tag, taggings []Tagging) error {
	ids := make([]string, len(tags))
	slugs := make([]string, len(tags))
	labels := make([]string, len(tags))
	counts := make([]int64, len(tags))
	var children, parents []string
	for i, t := range tags {
		ids[i], slugs[i], labels[i], counts[i] = t.ID, t.Slug, t.Label, int64(t.CardCount)
		for _, p := range t.ParentIDs {
			children, parents = append(children, t.ID), append(parents, p)
		}
	}
	oracleIDs := make([]string, len(taggings))
	tagIDs := make([]string, len(taggings))
	for i, t := range taggings {
		oracleIDs[i], tagIDs[i] = t.OracleID, t.TagID
	}

	tx, err := r.db.BeginTxx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() {
		_ = tx.Rollback()
	}()
	// DELETE rather than TRUNCATE: readers keep the previous data until commit.
	for _, step := range []struct {
		query string
		args  []any
	}{
		{query: `DELETE FROM tamiyo.tagger_tags`},
		{query: `DELETE FROM tamiyo.tagger_tag_parents`},
		{query: `DELETE FROM tamiyo.tagger_taggings`},
		{`INSERT INTO tamiyo.tagger_tags (id, slug, label, card_count)
			SELECT * FROM unnest($1::uuid[], $2::text[], $3::text[], $4::int[])`,
			[]any{pq.Array(ids), pq.Array(slugs), pq.Array(labels), pq.Array(counts)}},
		{`INSERT INTO tamiyo.tagger_tag_parents (tag_id, parent_id)
			SELECT * FROM unnest($1::uuid[], $2::uuid[]) ON CONFLICT DO NOTHING`,
			[]any{pq.Array(children), pq.Array(parents)}},
		{`INSERT INTO tamiyo.tagger_taggings (oracle_id, tag_id)
			SELECT * FROM unnest($1::uuid[], $2::uuid[]) ON CONFLICT DO NOTHING`,
			[]any{pq.Array(oracleIDs), pq.Array(tagIDs)}},
	} {
		if _, err := tx.ExecContext(ctx, step.query, step.args...); err != nil {
			return fmt.Errorf("replacing tagger tags: %w", err)
		}
	}
	return tx.Commit()
}
