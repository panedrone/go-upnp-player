package handlers

import (
	"github.com/gofiber/fiber/v3"

	"github.com/panedrone/go-upnp-player/internal/config"
	"github.com/panedrone/go-upnp-player/internal/library"
	"github.com/panedrone/go-upnp-player/internal/services"
)

// treeNodeDTO is a tree node with its star.
type treeNodeDTO struct {
	library.Node
	Starred bool `json:"starred,omitempty"`
}

// Tree handles GET /api/tree?path= : children of a node ("" means the roots).
func Tree(c fiber.Ctx) error {
	nodes := library.Children(c.Query("path"))
	starred := services.StarredSet(config.Get().Starred)
	out := make([]treeNodeDTO, len(nodes))
	for i, n := range nodes {
		out[i] = treeNodeDTO{Node: n, Starred: n.Kind == "dir" && starred[n.Path]}
	}
	return c.JSON(out)
}

type starDTO struct {
	Path string `json:"path"`
	On   bool   `json:"on"`
}

// PutStarred handles PUT /api/starred: stars a folder or takes the star off.
func PutStarred(c fiber.Ctx) error {
	var in starDTO
	if err := c.Bind().Body(&in); err != nil || in.Path == "" {
		return fiber.NewError(fiber.StatusBadRequest, "path required")
	}
	if err := config.Update(func(cfg *config.Config) {
		cfg.Starred = services.SetStarred(cfg.Starred, in.Path, in.On)
	}); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// Tracks handles GET /api/tracks?path= : all tracks under a node.
func Tracks(c fiber.Ctx) error {
	tracks := library.TracksUnder(c.Query("path"))
	if tracks == nil {
		tracks = []*library.Track{}
	}
	return c.JSON(tracks)
}

// TrackProperties handles GET /api/track/:id/properties: what the properties panel shows.
func TrackProperties(c fiber.Ctx) error {
	t := library.Get(c.Params("id"))
	if t == nil {
		return fiber.ErrNotFound
	}
	p, err := library.PropertiesOf(t)
	if err != nil {
		return err
	}
	return c.JSON(p)
}

// Search — GET /api/search?q=
func Search(c fiber.Ctx) error {
	tracks := library.Search(c.Query("q"), 2000)
	if tracks == nil {
		tracks = []*library.Track{}
	}
	return c.JSON(tracks)
}

// Rescan handles POST /api/library/rescan (runs in the background).
func Rescan(c fiber.Ctx) error {
	go library.Scan(config.Get().Roots)
	return c.SendStatus(fiber.StatusAccepted)
}

type settingsDTO struct {
	Roots []string `json:"roots"`
}

type settingsOutDTO struct {
	Roots       []string `json:"roots"`
	CheckUpdate bool     `json:"checkUpdate"`
}

// GetSettings — GET /api/settings
func GetSettings(c fiber.Ctx) error {
	cfg := config.Get()
	roots := cfg.Roots
	if roots == nil {
		roots = []string{}
	}
	return c.JSON(settingsOutDTO{Roots: roots, CheckUpdate: cfg.CheckUpdate})
}

// PutCheckUpdate handles PUT /api/settings/check-update: whether the player asks for a
// newer version at start. Takes effect at the next start.
func PutCheckUpdate(c fiber.Ctx) error {
	var in struct {
		On bool `json:"on"`
	}
	if err := c.Bind().Body(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := config.Update(func(cfg *config.Config) { cfg.CheckUpdate = in.On }); err != nil {
		return err
	}
	return c.SendStatus(fiber.StatusNoContent)
}

// PutSettings handles PUT /api/settings: saves the folders and rescans.
func PutSettings(c fiber.Ctx) error {
	var in settingsDTO
	if err := c.Bind().Body(&in); err != nil {
		return fiber.NewError(fiber.StatusBadRequest, err.Error())
	}
	if err := config.Update(func(cfg *config.Config) { cfg.Roots = in.Roots }); err != nil {
		return err
	}
	go library.Scan(in.Roots)
	return c.SendStatus(fiber.StatusNoContent)
}
