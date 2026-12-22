package level_test

import (
	"os"
	"testing"

	"github.com/blagawuga/raftgame/internal/curriculum"
)

// TestMain gives the tests a freshly initialised exercise folder.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "raftgame-levels-")
	if err != nil {
		panic(err)
	}
	if _, err := curriculum.Init(dir + "/levels"); err != nil {
		panic(err)
	}
	os.Setenv("RAFTGAME_HOME", dir+"/levels")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
