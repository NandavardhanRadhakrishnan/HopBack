package agent

import (
	"errors"
	"fmt"
	"os"

	"github.com/NandavardhanRadhakrishnan/HopBack/internal/fsutil"
	"github.com/NandavardhanRadhakrishnan/HopBack/internal/protocol"
)

// InstallParkSkill refreshes only older, Hopback-owned copies.
func InstallParkSkill(p string, content []byte) error {
	b, err := os.ReadFile(p)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		return err
	default:
		v, ok := protocol.ParseMarkerVersion(b)
		if !ok {
			return fmt.Errorf("%s: %w", p, ErrNotOwned)
		}
		if v >= protocol.TemplateVersion {
			return nil
		}
	}
	return fsutil.WriteFileAtomic(p, content, 0o644)
}
