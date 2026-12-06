package infrastructure

import "github.com/dinhson22121/qworkflows/internal/qgateruns/domain"

func (d runDTO) toDomain() domain.Run {
	return domain.Run{
		ID:        d.ID,
		RepoName:  d.RepoName,
		Branch:    d.Branch,
		TicketKey: d.TicketKey,
		Commit:    d.Commit,
		Trigger:   d.Trigger,
		Status:    d.Status,
		Error:     d.Error,
		CreatedAt: d.CreatedAt,
		Findings: domain.SeverityCounts{
			Critical: d.Findings.Critical,
			Major:    d.Findings.Major,
			Minor:    d.Findings.Minor,
			Info:     d.Findings.Info,
		},
		CostUSD: d.EstimatedCostUSD,
		Model:   d.model(),
	}
}

func (d runDTO) model() string {
	if d.Provenance == nil {
		return ""
	}
	return d.Provenance.Model
}

func (d detailDTO) toDomain() domain.Detail {
	detail := domain.Detail{Run: d.runDTO.toDomain()}
	if d.Report == nil {
		return detail
	}
	detail.FindingCount = len(d.Report.Findings)
	if d.Report.Gate != nil {
		detail.GatePassed = d.Report.Gate.Passed
	}
	return detail
}
