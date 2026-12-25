package app

import (
	companionapi "github.com/dinhson22121/qworkflows/internal/companion/api"
	companionapp "github.com/dinhson22121/qworkflows/internal/companion/application"
	companioninfra "github.com/dinhson22121/qworkflows/internal/companion/infrastructure"
	dashboardapi "github.com/dinhson22121/qworkflows/internal/dashboard/api"
	"github.com/dinhson22121/qworkflows/internal/platform/config"
)

func newCompanionCharacter(cfg config.Config) (*companionapp.OwnCharacter, dashboardapi.CompanionCharacter) {
	if cfg.CompanionVRM == "" {
		return nil, dashboardapi.CompanionCharacter{}
	}
	character, err := companionapp.LoadCharacter(companioninfra.CharacterFiles{}, cfg.CompanionVRM)
	if err != nil {
		logf("QW_COMPANION_VRM: %v; using the bundled character", err)
		return nil, dashboardapi.CompanionCharacter{}
	}
	url := companionapi.CharacterPath + "?v=" + character.Version()
	return character, dashboardapi.CompanionCharacter{URL: url, Credit: character.Credit()}
}
