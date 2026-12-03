package api

import (
	"github.com/inboxes-cig/bastion/internal/customfilter"
	"github.com/inboxes-cig/bastion/internal/db"
)

func validateCustomFilters(rules []db.CustomFilter) error {
	return customfilter.Validate(rules)
}

func filterList(p *[]db.CustomFilter) []db.CustomFilter {
	if p == nil {
		return nil
	}
	return *p
}
