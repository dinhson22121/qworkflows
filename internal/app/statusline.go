package app

import (
	"io"

	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	dashboardapp "github.com/dinhson22121/qworkflows/internal/dashboard/application"
	dashboardinfra "github.com/dinhson22121/qworkflows/internal/dashboard/infrastructure"
)

func RunStatusLine(in io.Reader, out io.Writer, limitsFile string) error {
	recorder := dashboardapp.RecordLimits{Store: dashboardinfra.LimitsFile{Path: limitsFile}}
	return dashboardapi.RunStatusLine(in, out, recorder)
}
