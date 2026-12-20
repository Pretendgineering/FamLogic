// Package gen builds the synthetic Cedar and Lake fixtures. The same seed
// always gives byte-identical output. It uses made-up people only.
package gen

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
)

// Fixtures is the whole generated set: people, groups, memberships, devices.
type Fixtures struct {
	Seed        uint64       `json:"seed"`
	Groups      []Group      `json:"groups"`
	People      []Person     `json:"people"`
	Memberships []Membership `json:"memberships"`
	Devices     []Device     `json:"devices"`
}

type Group struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

type Person struct {
	ID          string `json:"id"`
	DisplayName string `json:"displayName"`
	HasLogin    bool   `json:"hasLogin"`
}

// Membership ties one person to one group. The same person in two groups has
// two membership IDs.
type Membership struct {
	ID       string `json:"id"`
	Group    string `json:"group"`
	Person   string `json:"person"`
	Role     string `json:"role"`
	Revoked  bool   `json:"revoked,omitempty"`
	Elevated bool   `json:"elevated,omitempty"`
}

type Device struct {
	ID         string `json:"id"`
	Group      string `json:"group"`
	Membership string `json:"membership,omitempty"`
	Kind       string `json:"kind"`
	Revoked    bool   `json:"revoked,omitempty"`
}

type member struct {
	group, name, role        string
	login, revoked, elevated bool
}

// People who appear in both groups, and display names that mean different
// people in each group, as spec 10.2 requires.
var roster = []member{
	{"Cedar", "Jules", "group_admin", true, false, true},
	{"Cedar", "Robin", "easy_viewing", true, false, false},
	{"Cedar", "Casey", "viewer", true, false, false},
	{"Cedar", "Sam", "grandparent", true, false, false},
	{"Cedar", "Avery", "teen", true, false, false},
	{"Cedar", "Morgan", "adult", true, false, false},
	{"Cedar", "Quinn", "younger_child", false, false, false},
	{"Cedar", "Rowan", "friend", true, true, false},
	{"Lake", "Jules", "adult", true, false, false},
	{"Lake", "Sam", "group_admin", true, false, false},
	{"Lake", "Dana", "older_child", true, false, false},
	{"Lake", "Kit", "friend", true, false, false},
	{"Lake", "Nora", "no_login_profile", false, false, false},
}

func id(r *rand.Rand, prefix string) string {
	return fmt.Sprintf("%s_%08x", prefix, r.Uint32())
}

// Generate returns the fixtures for a seed.
func Generate(seed uint64) Fixtures {
	r := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	f := Fixtures{Seed: seed}
	groupID := map[string]string{}
	for _, g := range []string{"Cedar", "Lake"} {
		groupID[g] = id(r, "grp")
		f.Groups = append(f.Groups, Group{ID: groupID[g], Name: g})
	}
	// One person per distinct (name, who) identity. Jules is the same person in
	// both groups; Sam is a different person in each.
	personID := map[string]string{}
	person := func(m member) string {
		key := m.name
		if m.name == "Sam" {
			key = "Sam@" + m.group
		}
		if p, ok := personID[key]; ok {
			return p
		}
		p := id(r, "per")
		personID[key] = p
		f.People = append(f.People, Person{ID: p, DisplayName: m.name, HasLogin: m.login})
		return p
	}
	memID := map[string]string{}
	for _, m := range roster {
		p := person(m)
		mid := id(r, "mem")
		memID[m.group+"/"+m.name] = mid
		f.Memberships = append(f.Memberships, Membership{ID: mid, Group: groupID[m.group], Person: p, Role: m.role, Revoked: m.revoked, Elevated: m.elevated})
	}
	dev := func(group, who, kind string, revoked bool) {
		d := Device{ID: id(r, "dev"), Group: groupID[group], Kind: kind, Revoked: revoked}
		if who != "" {
			d.Membership = memID[group+"/"+who]
		}
		f.Devices = append(f.Devices, d)
	}
	dev("Cedar", "Jules", "phone", false)
	dev("Cedar", "Robin", "tablet", false)
	dev("Cedar", "Casey", "phone", false)
	dev("Cedar", "Rowan", "phone", true) // revoked session
	dev("Cedar", "", "shared_display", false)
	dev("Cedar", "", "scoped_integration", false)
	dev("Lake", "Jules", "phone", false)
	dev("Lake", "Sam", "web", false)
	dev("Lake", "", "shared_display", false)
	return f
}

// JSON renders fixtures as stable, indented JSON ending in a newline.
func JSON(f Fixtures) ([]byte, error) {
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, err
	}
	return append(b, '\n'), nil
}
