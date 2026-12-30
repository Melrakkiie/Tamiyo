package effect

import (
	"context"
	"errors"
	"time"

	"go.uber.org/zap"

	"Melrakkiie/Tamiyo/internal/scryfall"
)

const (
	refreshInterval = 24 * time.Hour
	retryInterval   = 15 * time.Minute
)

type Tagging struct {
	OracleID string
	TagID    string
}

type tagSource interface {
	OracleTags(ctx context.Context) ([]scryfall.OracleTag, error)
}

type tagStore interface {
	// Replace swaps all tags and taggings at once.
	Replace(ctx context.Context, tags []Tag, taggings []Tagging) error
}

type Refresher struct {
	store           tagStore
	source          tagSource
	logger          *zap.Logger
	refreshInterval time.Duration
	retryInterval   time.Duration
}

func NewRefresher(store tagStore, source tagSource, logger *zap.Logger) *Refresher {
	return &Refresher{
		store:           store,
		source:          source,
		logger:          logger,
		refreshInterval: refreshInterval,
		retryInterval:   retryInterval,
	}
}

func (r *Refresher) Refresh(ctx context.Context) error {
	file, err := r.source.OracleTags(ctx)
	if err != nil {
		return err
	}
	tags, taggings := index(file)
	if len(taggings) == 0 {
		return errors.New("oracle tags file has no tagging")
	}
	if err := r.store.Replace(ctx, tags, taggings); err != nil {
		return err
	}
	r.logger.Info("card effects refreshed", zap.Int("tags", len(tags)), zap.Int("taggings", len(taggings)))
	return nil
}

// index splits the file into tags and taggings, counting for each tag the
// cards it has itself or through a descendant.
func index(file []scryfall.OracleTag) ([]Tag, []Tagging) {
	parents := make(map[string][]string, len(file))
	for _, t := range file {
		parents[t.ID] = t.ParentIDs
	}

	var taggings []Tagging
	cardTags := map[string][]string{}
	for _, t := range file {
		for _, oracleID := range t.OracleIDs {
			taggings = append(taggings, Tagging{OracleID: oracleID, TagID: t.ID})
			cardTags[oracleID] = append(cardTags[oracleID], t.ID)
		}
	}

	closures := make(map[string]map[string]bool, len(file))
	for _, t := range file {
		closures[t.ID] = ancestors(t.ID, parents)
		closures[t.ID][t.ID] = true
	}
	counts := make(map[string]int, len(file))
	for _, ids := range cardTags {
		all := map[string]bool{}
		for _, id := range ids {
			for a := range closures[id] {
				all[a] = true
			}
		}
		for id := range all {
			counts[id]++
		}
	}

	tags := make([]Tag, len(file))
	for i, t := range file {
		tags[i] = Tag{ID: t.ID, Slug: t.Slug, Label: t.Label, ParentIDs: t.ParentIDs, CardCount: counts[t.ID]}
	}
	return tags, taggings
}

func (r *Refresher) Run(ctx context.Context) {
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		delay := r.refreshInterval
		if err := r.Refresh(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			r.logger.Warn("refreshing card effects failed", zap.Error(err), zap.Duration("retry_in", r.retryInterval))
			delay = r.retryInterval
		}
		timer.Reset(delay)
	}
}
