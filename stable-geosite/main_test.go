package main

import (
	"bytes"
	"testing"

	router "github.com/v2fly/v2ray-core/v5/app/router/routercommon"
	"google.golang.org/protobuf/proto"
)

func encodeList(t *testing.T, sites ...*router.GeoSite) []byte {
	t.Helper()
	data, err := proto.Marshal(&router.GeoSiteList{Entry: sites})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestStableGeoSite(t *testing.T) {
	a := &router.Domain{Type: router.Domain_Full, Value: "example.org"}
	b := &router.Domain{Type: router.Domain_RootDomain, Value: a.Value}
	c := &router.Domain{Type: a.Type, Value: a.Value, Attribute: []*router.Domain_Attribute{
		{Key: "test", TypedValue: &router.Domain_Attribute_BoolValue{BoolValue: true}},
	}}
	site := func(rules ...*router.Domain) *router.GeoSite {
		return &router.GeoSite{CountryCode: "A", Domain: rules}
	}
	other := &router.GeoSite{CountryCode: "Z", Domain: []*router.Domain{b}}
	legacy := encodeList(t, other, site(c, a, b))
	permuted := encodeList(t, site(a, a, c, b), other)
	out, err := stabilize(permuted, legacy)
	if err != nil || !bytes.Equal(out, legacy) {
		t.Fatalf("reordered build rotated the published file: %v", err)
	}

	dirty := encodeList(t, other, site(c, a, b, a, a))
	clean, err := stabilize(permuted, dirty)
	if err != nil {
		t.Fatal(err)
	}
	expected, removed, err := canonical(legacy)
	if err != nil || removed != 0 || !bytes.Equal(clean, expected) {
		t.Fatalf("failed to clean previous release: %v", err)
	}
	if again, err := stabilize(dirty, clean); err != nil || !bytes.Equal(again, clean) {
		t.Fatalf("changes in duplicate counts rotated the clean file: %v", err)
	}

	for name, changed := range map[string][]byte{
		"type":      encodeList(t, other, site(c, a, a, a)),
		"attribute": encodeList(t, other, site(a, a, b, a)),
		"category":  encodeList(t, site(c, a, b, a)),
	} {
		t.Run(name, func(t *testing.T) {
			first, err := stabilize(legacy, changed)
			if err != nil || bytes.Equal(first, changed) || bytes.Equal(first, legacy) {
				t.Fatalf("expected a new, sorted file: %v", err)
			}
			second, err := stabilize(permuted, changed)
			if err != nil || !bytes.Equal(first, second) {
				t.Fatalf("sort depends on input order: %v", err)
			}
			again, removed, err := canonical(first)
			if err != nil || removed != 0 || !bytes.Equal(first, again) {
				t.Fatalf("not idempotent: %v", err)
			}
		})
	}
}

func TestInvalidGeoSite(t *testing.T) {
	site := &router.GeoSite{CountryCode: "A"}
	valid := encodeList(t, site)
	for _, bad := range [][]byte{nil, {0xff}, encodeList(t, site, site), encodeList(t, &router.GeoSite{})} {
		if _, err := stabilize(bad, valid); err == nil {
			t.Fatal("accepted invalid build")
		}
		if _, err := stabilize(valid, bad); err == nil {
			t.Fatal("accepted invalid previous file")
		}
	}
}
