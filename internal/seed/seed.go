// Package seed fills an empty database with demo members, modules and layouts. It
// runs only in test mode (tech/04); the demo password is public on purpose.
package seed

import (
	"context"
	"log/slog"
	"time"

	"github.com/InfamousQ/brick_layout_manager/internal/auth"
	"github.com/InfamousQ/brick_layout_manager/internal/db"
	"github.com/InfamousQ/brick_layout_manager/internal/domain"
)

// DemoPassword is the password of every demo account (test servers only).
const DemoPassword = "brick-demo-password"

type demoUser struct {
	key, email, name, bio, website, status string
}

var users = []demoUser{
	// The first account becomes admin (rule 28).
	{"anna", "anna@example.com", "Anna Admin", "Runs the club's town layout.\nLikes trains more than anything.", "https://example.com/anna", "active"},
	{"ben", "ben@example.com", "Ben Builder", "Builds roads and shops.", "", "active"},
	{"cleo", "cleo@example.com", "Cleo Crafter", "Landscapes, rivers and parks.", "https://example.org", "active"},
	// Blocked: their public module must not appear anywhere (rule 51).
	{"bob", "bob@example.com", "Blocked Bob", "", "", "blocked"},
}

type plate = db.Plate

type demoModule struct {
	owner, name, visibility, description, projectURL string
	width, height                                    int
	hoursAgo                                         int
	copies                                           int // 0 here means the default, 1 (rule 94)
	plates                                           []plate
}

func dashes(y, from, to, step, length int, colour string) []plate {
	var out []plate
	for x := from; x+length-1 <= to; x += step {
		out = append(out, plate{X: x, Y: y, Width: length, Height: 1, Colour: colour})
	}
	return out
}

func rows(x, width, from, to, step int, colour string) []plate {
	var out []plate
	for y := from; y <= to; y += step {
		out = append(out, plate{X: x, Y: y, Width: width, Height: 1, Colour: colour})
	}
	return out
}

func concat(parts ...[]plate) []plate {
	var out []plate
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

// Plates are in drawing order: the first is at the bottom (tech/03).
var modules = []demoModule{
	{
		owner: "ben", name: "Corner shop", visibility: "public", width: 32, height: 32, hoursAgo: 1,
		description: "A corner shop with a bakery.\nBuilt for the 2027 club show.",
		projectURL:  "https://example.com/corner-shop",
		plates: concat([]plate{
			{X: 1, Y: 1, Width: 32, Height: 32, Colour: "medium-stone-grey", Note: "Sidewalk"},
			{X: 1, Y: 25, Width: 32, Height: 8, Colour: "dark-stone-grey", Note: "Road"},
		}, dashes(28, 2, 32, 6, 4, "white"), []plate{
			{X: 4, Y: 4, Width: 20, Height: 16, Colour: "bright-red", Note: "Shop"},
			{X: 4, Y: 19, Width: 20, Height: 1, Colour: "white", Note: "Awning"},
			{X: 12, Y: 16, Width: 4, Height: 3, Colour: "reddish-brown", Note: "Door"},
			{X: 6, Y: 8, Width: 4, Height: 4, Colour: "medium-azur"},
			{X: 18, Y: 8, Width: 4, Height: 4, Colour: "medium-azur"},
			{X: 27, Y: 6, Width: 2, Height: 2, Colour: "dark-green", Note: "Bins"},
		}),
	},
	{
		owner: "cleo", name: "Town park", visibility: "public", width: 32, height: 32, hoursAgo: 3,
		description: "A small park with a pond, paths and a few trees.",
		plates: []plate{
			{X: 1, Y: 1, Width: 32, Height: 32, Colour: "bright-green", Note: "Grass"},
			{X: 15, Y: 1, Width: 3, Height: 32, Colour: "brick-yellow", Note: "Path"},
			{X: 1, Y: 15, Width: 32, Height: 3, Colour: "brick-yellow", Note: "Path"},
			{X: 3, Y: 3, Width: 9, Height: 8, Colour: "dark-azur", Note: "Pond"},
			{X: 22, Y: 3, Width: 5, Height: 5, Colour: "dark-green"},
			{X: 25, Y: 9, Width: 4, Height: 4, Colour: "dark-green"},
			{X: 4, Y: 22, Width: 6, Height: 6, Colour: "dark-green"},
			{X: 22, Y: 22, Width: 7, Height: 7, Colour: "earth-green"},
			{X: 20, Y: 19, Width: 3, Height: 1, Colour: "reddish-brown", Note: "Bench"},
			{X: 12, Y: 24, Width: 2, Height: 2, Colour: "bright-purple"},
			{X: 10, Y: 28, Width: 2, Height: 2, Colour: "bright-yellow"},
		},
	},
	{
		owner: "ben", name: "Straight road", visibility: "public", width: 32, height: 16, hoursAgo: 6, copies: 4,
		description: "A plain straight road. I bring four of these.",
		plates: concat([]plate{
			{X: 1, Y: 1, Width: 32, Height: 16, Colour: "medium-stone-grey", Note: "Sidewalks"},
			{X: 1, Y: 4, Width: 32, Height: 9, Colour: "dark-stone-grey", Note: "Road"},
		}, dashes(8, 2, 32, 6, 4, "white")),
	},
	{
		owner: "cleo", name: "River bend", visibility: "public", width: 48, height: 32, hoursAgo: 12,
		description: "A river with a wooden bridge.",
		plates: []plate{
			{X: 1, Y: 1, Width: 48, Height: 32, Colour: "bright-yellowish-green"},
			{X: 1, Y: 6, Width: 14, Height: 6, Colour: "bright-blue", Note: "River"},
			{X: 12, Y: 9, Width: 8, Height: 10, Colour: "bright-blue"},
			{X: 17, Y: 15, Width: 14, Height: 6, Colour: "bright-blue"},
			{X: 28, Y: 18, Width: 8, Height: 10, Colour: "bright-blue"},
			{X: 33, Y: 24, Width: 16, Height: 6, Colour: "bright-blue"},
			{X: 22, Y: 13, Width: 3, Height: 10, Colour: "reddish-brown", Note: "Bridge"},
			{X: 6, Y: 20, Width: 3, Height: 3, Colour: "sand-green"},
			{X: 40, Y: 5, Width: 4, Height: 4, Colour: "earth-green"},
		},
	},
	{
		owner: "anna", name: "Train station", visibility: "public", width: 64, height: 32, hoursAgo: 24,
		description: "Two tracks, a platform and the station building.",
		projectURL:  "https://example.com/anna/station",
		plates: []plate{
			{X: 1, Y: 1, Width: 64, Height: 32, Colour: "sand-green"},
			{X: 1, Y: 4, Width: 64, Height: 8, Colour: "brick-yellow", Note: "Platform"},
			{X: 10, Y: 1, Width: 24, Height: 6, Colour: "sand-yellow", Note: "Station building"},
			{X: 10, Y: 1, Width: 24, Height: 2, Colour: "dark-brown", Note: "Roof"},
			{X: 1, Y: 14, Width: 64, Height: 5, Colour: "dark-stone-grey", Note: "Track 1"},
			{X: 1, Y: 15, Width: 64, Height: 1, Colour: "medium-stone-grey"},
			{X: 1, Y: 17, Width: 64, Height: 1, Colour: "medium-stone-grey"},
			{X: 1, Y: 22, Width: 64, Height: 5, Colour: "dark-stone-grey", Note: "Track 2"},
			{X: 1, Y: 23, Width: 64, Height: 1, Colour: "medium-stone-grey"},
			{X: 1, Y: 25, Width: 64, Height: 1, Colour: "medium-stone-grey"},
			{X: 40, Y: 6, Width: 4, Height: 1, Colour: "reddish-brown", Note: "Bench"},
		},
	},
	{
		owner: "anna", name: "Farm field", visibility: "public", width: 32, height: 32, hoursAgo: 48, copies: 2,
		description: "Rows of crops and a red barn.",
		plates: concat([]plate{
			{X: 1, Y: 1, Width: 32, Height: 32, Colour: "reddish-brown", Note: "Soil"},
		}, rows(2, 30, 2, 31, 3, "bright-yellowish-green"), []plate{
			{X: 22, Y: 22, Width: 9, Height: 9, Colour: "new-dark-red", Note: "Barn"},
			{X: 22, Y: 22, Width: 9, Height: 1, Colour: "white"},
		}),
	},
	// Hidden: only Ben (and admins) can open it; never in the gallery (rule 43).
	{
		owner: "ben", name: "Secret project", visibility: "hidden", width: 16, height: 16, hoursAgo: 2,
		plates: []plate{{X: 1, Y: 1, Width: 16, Height: 16, Colour: "bright-blue", Note: "Don't tell anyone"}},
	},
	// Public, but its owner is blocked: shown to no one but admins (rule 51).
	{
		owner: "bob", name: "Spam module", visibility: "public", width: 8, height: 8, hoursAgo: 0,
		plates: []plate{{X: 1, Y: 1, Width: 8, Height: 8, Colour: "bright-purple"}},
	},
}

type demoItem struct {
	kind, name     string // a demo module's or layout's name
	x, y, rotation int
}

type demoLayout struct {
	owner, name, visibility, description string
	width, height, hoursAgo              int
	items                                []demoItem
}

// Layouts, inner ones first so the outer ones can place them (rules 85–93).
// Town centre places Ben's one Corner shop twice and the club layout Anna's
// two Farm fields three times, so both show the copies warning (rule 94).
var layouts = []demoLayout{
	{
		owner: "ben", name: "Town centre", visibility: "public", width: 96, height: 48, hoursAgo: 2,
		description: "The shops and the park, with the road in front.",
		items: []demoItem{
			{"module", "Corner shop", 1, 1, 0}, {"module", "Town park", 33, 1, 0}, {"module", "Corner shop", 65, 1, 90},
			{"module", "Straight road", 1, 33, 0}, {"module", "Straight road", 33, 33, 0}, {"module", "Straight road", 65, 33, 0},
		},
	},
	{
		owner: "anna", name: "Club layout 2027", visibility: "public", width: 160, height: 96, hoursAgo: 1,
		description: "Our plan for the 2027 club show: the station, Ben's town centre and the countryside.",
		items: []demoItem{
			{"module", "Train station", 1, 1, 0}, {"module", "Farm field", 65, 1, 0}, {"module", "River bend", 97, 1, 0},
			{"layout", "Town centre", 1, 33, 0}, {"module", "Farm field", 97, 33, 0}, {"module", "Farm field", 129, 33, 90},
			{"module", "River bend", 113, 65, 180},
		},
	},
	// Hidden: only Ben (and admins) can open it.
	{
		owner: "ben", name: "Draft", visibility: "hidden", width: 64, height: 32, hoursAgo: 0,
		items: []demoItem{{"module", "Secret project", 1, 1, 0}, {"module", "Straight road", 17, 1, 0}},
	},
}

// Run fills the database with demo data if it has no users yet.
func Run(ctx context.Context, store *db.Store, log *slog.Logger) error {
	n, err := store.CountUsers(ctx)
	if err != nil || n > 0 {
		return err
	}
	hash := auth.HashPassword(DemoPassword)
	ids := map[string]string{}
	for _, d := range users {
		u, err := store.CreateUser(ctx, db.NewUser{
			ID: auth.NewID("u"), Email: d.email, DisplayName: d.name,
			PasswordHash: hash, Status: d.status, EmailConfirmed: true,
		})
		if err != nil {
			return err
		}
		if _, err := store.UpdateProfile(ctx, u.ID, db.ProfileChange{
			DisplayName: d.name, Bio: d.bio, WebsiteURL: d.website, Language: u.Language, CommentOrder: u.CommentOrder,
		}); err != nil {
			return err
		}
		ids[d.key] = u.ID
	}
	now := time.Now()
	type placed struct {
		id            string
		width, height int
	}
	byName := map[string]placed{}
	for _, d := range modules {
		for i := range d.plates {
			d.plates[i].Studs = true
		}
		id := auth.NewID("m")
		byName["module "+d.name] = placed{id, d.width, d.height}
		err := store.InsertModule(ctx, db.Module{
			ID: id, OwnerID: ids[d.owner], Name: d.name, Width: d.width, Height: d.height,
			Visibility: d.visibility, Description: d.description, ProjectURL: d.projectURL,
			Plates: d.plates, BaseStuds: true, Copies: max(d.copies, 1), UpdatedAt: now.Add(-time.Duration(d.hoursAgo) * time.Hour),
		})
		if err != nil {
			return err
		}
	}
	for _, d := range layouts {
		l := db.Layout{
			ID: auth.NewID("l"), OwnerID: ids[d.owner], Name: d.name, Width: d.width, Height: d.height,
			Visibility: d.visibility, Description: d.description, Copies: 1, UpdatedAt: now.Add(-time.Duration(d.hoursAgo) * time.Hour),
		}
		for _, it := range d.items {
			p := byName[it.kind+" "+it.name]
			l.Items = append(l.Items, db.LayoutItem{
				LayoutItem: domain.LayoutItem{ID: auth.NewID("i"), Kind: it.kind, Ref: p.id, X: it.x, Y: it.y, Rotation: it.rotation},
				LastName:   it.name, LastWidth: p.width, LastHeight: p.height,
			})
		}
		if err := store.InsertLayout(ctx, l); err != nil {
			return err
		}
		byName["layout "+d.name] = placed{l.ID, d.width, d.height}
	}
	log.Info("demo data added", "users", len(users), "modules", len(modules), "layouts", len(layouts), "password", DemoPassword)
	return nil
}
