package clients

import (
	"slices"
	"testing"
)

func TestCatalog(t *testing.T) {
	a := Adapter{Name: "example", SessionID: "EXAMPLE_SESSION", Prepare: func(s Session) ([]string, []string, error) { return s.Args, s.Env, nil }}
	c := New(a)
	if !c.Has("example") || c.Has("unknown") || len(c.Managed()) != 0 || !slices.Equal(c.Links(), []string{"example", "stackrudder"}) {
		t.Fatal(c)
	}
	for _, name := range []string{"", "../unsafe", "stackrudder", "work", "example", "--unsafe"} {
		t.Run(name, func(t *testing.T) {
			defer func() {
				if recover() == nil {
					t.Error("accepted invalid adapter")
				}
			}()
			b := a
			b.Name = name
			New(a, b)
		})
	}
}
