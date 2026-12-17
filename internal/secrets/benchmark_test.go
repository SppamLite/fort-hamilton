package secrets

import (
	"fmt"
	"slices"
	"testing"
)

// Measure memory-only operations, excluding key generation and filesystem I/O.
// Edits and rotation include authentication of the old file and verification
// of the new one, as in FileStore. Multiple edits change 10% of the rows (at least two).
func BenchmarkEnvironment(b *testing.B) {
	key := testKey(b)
	for _, n := range []int{10, 100, 1000} {
		rows := environment(n)
		data, _ := fixture(b, key, rows)
		for _, op := range []string{"create", "decrypt", "single", "multiple", "rotate"} {
			b.Run(fmt.Sprintf("%s/%d", op, n), func(b *testing.B) {
				next := slices.Clone(rows)
				if op == "single" || op == "multiple" {
					count := 1
					if op == "multiple" {
						count = max(2, n/10)
					}
					for i := range count {
						next[i].Value += "!"
					}
				}
				b.ReportAllocs()
				for b.Loop() {
					var o *opened
					var out []byte
					var err error
					if op != "create" {
						o, err = unlock(data, key)
						if err != nil {
							b.Fatal(err)
						}
					}
					switch op {
					case "create", "rotate":
						out, err = sealNew(next, "demo", key)
					case "single", "multiple":
						out, err = o.seal(next, "demo")
					}
					if o != nil {
						o.clear()
					}
					if err != nil {
						b.Fatal(err)
					}
					if op != "decrypt" {
						if err := verify(out, key, "demo", next); err != nil {
							b.Fatal(err)
						}
					}
				}
			})
		}
	}
}
