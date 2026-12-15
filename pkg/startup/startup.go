// Package startup handles the steps every Meta-Printer binary performs after
// reading its configuration: help, version and the startup banner.
package startup

import (
	"fmt"

	"github.com/rs/zerolog/log"
	"github.com/valentin-kaiser/go-core/flag"
	"github.com/valentin-kaiser/go-core/version"
)

// Begin prints help or the version if requested and returns false. Otherwise
// it logs the startup banner, plus build details in debug mode, and returns
// true. binary is the executable name, role describes it in the banner.
func Begin(binary, role string) (proceed bool) {
	if flag.Help {
		flag.PrintHelp()
		return false
	}

	if flag.Version {
		log.Info().Str("version", version.String()).Msg(binary)
		fmt.Print(version.String())
		return false
	}

	log.Info().Msgf("=== Meta-Printer %s %s ===", role, version.String())
	if flag.Debug {
		logDebugInfo()
	}
	return true
}

func logDebugInfo() {
	log.Debug().Msgf("[Init] running in debug mode")
	log.Debug().Msgf("[App] data path: %s", flag.Path)

	log.Debug().Msgf("[Git] git tag: %s", version.GitTag)
	log.Debug().Msgf("[Git] git commit: %s", version.GitCommit)
	log.Debug().Msgf("[Git] git short: %s", version.GitShort)
	log.Debug().Msgf("[Git] build date: %s", version.BuildDate)
	log.Debug().Msgf("[Runtime] version: %s %s", version.GoVersion, version.Platform)

	for _, mod := range version.Modules {
		log.Debug().Msgf("[Module] %s %s %s", mod.Path, mod.Version, mod.Sum)
	}
}
