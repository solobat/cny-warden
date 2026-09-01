package app

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/tomasyang/cny-warden/server/internal/domain"
)

type companyQualityEvidenceCache struct {
	Sources  []domain.CompanyQualitySource `json:"sources"`
	Warnings []string                      `json:"warnings"`
}

func (s *Service) CompanyQualityEvidence(ctx context.Context, code string, force bool) ([]domain.CompanyQualitySource, []string, bool) {
	code = domain.NormalizeCode(strings.ToUpper(code))
	key := "quality-evidence:v2:" + code
	if !force {
		payload, found, _, err := s.store.GetCache(ctx, key, false)
		var cached companyQualityEvidenceCache
		if err == nil && found && json.Unmarshal(payload, &cached) == nil {
			return cached.Sources, cached.Warnings, true
		}
	}
	sources, warnings := s.tushare.CompanyQualityEvidence(ctx, code)
	cache := companyQualityEvidenceCache{Sources: sources, Warnings: warnings}
	if payload, err := json.Marshal(cache); err == nil {
		_ = s.store.PutCache(ctx, key, "tushare_quality_evidence", payload, s.cfg.MetadataCacheTTL)
	}
	return sources, warnings, false
}
