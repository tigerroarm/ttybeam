package share

import (
	"errors"
	"fmt"

	"github.com/tigerroarm/ttybeam/internal/localize"
)

func text(english, chinese string) string {
	return localize.Text(localize.Detect(), english, chinese)
}

func localizedError(english, chinese string) error {
	return errors.New(text(english, chinese))
}

func localizedErrorf(english, chinese string, args ...any) error {
	return fmt.Errorf(text(english, chinese), args...)
}
