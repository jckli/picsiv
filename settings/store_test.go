package settings

import (
	"os"
	"testing"
)

func TestStoreReload(t *testing.T) {
	uri := os.Getenv("PICSIV_TEST_MONGODB_URI")
	if uri == "" {
		t.Skip("requires a disposable test database")
	}
	s, err := Open(uri)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Save("1", func(p *Platforms) { p.Twitter = true })
	s.Close()
	if err != nil {
		t.Fatal(err)
	}
	s, err = Open(uri)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Get("1") != (Platforms{Twitter: true}) || s.Get("2") != (Platforms{}) {
		t.Fatal("incorrect settings after reconnect")
	}
}
