// Command stable-geosite orders a GeoSite build before checksumming it.
// Use the builder's Go module so both programs use the same protobuf schema.
package main

import (
	"bytes"
	"cmp"
	"fmt"
	"log"
	"os"
	"slices"

	router "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

func canonical(data []byte) ([]byte, error) {
	var list router.GeoSiteList
	if err := proto.Unmarshal(data, &list); err != nil {
		return nil, err
	}
	if len(list.Entry) == 0 {
		return nil, fmt.Errorf("empty GeoSite list")
	}
	slices.SortFunc(list.Entry, func(a, b *router.GeoSite) int {
		return cmp.Compare(a.CountryCode, b.CountryCode)
	})
	encode := proto.MarshalOptions{Deterministic: true}
	for i, site := range list.Entry {
		if site.CountryCode == "" || (i > 0 && list.Entry[i-1].CountryCode == site.CountryCode) {
			return nil, fmt.Errorf("missing or duplicate GeoSite category %q", site.CountryCode)
		}
		// Compare complete records, including rule type and attributes. Keep
		// duplicates and leave the fields inside each individual rule intact.
		type rule struct {
			key    []byte
			domain *router.Domain
		}
		rules := make([]rule, len(site.Domain))
		for j, d := range site.Domain {
			key, err := encode.Marshal(d)
			if err != nil {
				return nil, err
			}
			rules[j] = rule{key, d}
		}
		slices.SortFunc(rules, func(a, b rule) int { return bytes.Compare(a.key, b.key) })
		for j, r := range rules {
			site.Domain[j] = r.domain
		}
	}
	return encode.Marshal(&list)
}

func stabilize(build, previous []byte) ([]byte, error) {
	next, err := canonical(build)
	if err != nil {
		return nil, fmt.Errorf("new GeoSite: %w", err)
	}
	old, err := canonical(previous)
	if err != nil {
		return nil, fmt.Errorf("previous GeoSite: %w", err)
	}
	// The first run may follow a release with arbitrary ordering. Don't
	// rotate clients' backups just to migrate to the canonical ordering.
	if bytes.Equal(next, old) {
		return previous, nil
	}
	return next, nil
}

func read(path string) []byte {
	data, err := os.ReadFile(path)
	if err != nil {
		log.Fatal(err)
	}
	return data
}

func main() {
	if len(os.Args) != 4 {
		log.Fatal("usage: stable-geosite BUILD PREVIOUS OUTPUT")
	}
	previous := read(os.Args[2])
	out, err := stabilize(read(os.Args[1]), previous)
	if err != nil {
		log.Fatal(err)
	}
	if bytes.Equal(out, previous) {
		log.Print("GeoSite rules unchanged, retaining published bytes")
	} else {
		log.Print("GeoSite rules changed, writing sorted data")
	}
	if err := os.WriteFile(os.Args[3], out, 0644); err != nil {
		log.Fatal(err)
	}
}
