package headless

import (
	"os"
	"testing"

	"github.com/wzshiming/jumpway/app/supervisor/supervisortest"
)

func TestMain(m *testing.M) {
	supervisortest.Main()
	os.Exit(m.Run())
}
