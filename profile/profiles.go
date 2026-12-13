package profile

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"github.com/dalugm/veer/engine"
	"github.com/dalugm/veer/settings"
)

// AddLocal validates a local Xray configuration and adds a reference to it.
// The original profile slice stays intact until the caller publishes the edit.
func AddLocal(c *settings.Config, name, path string) error {
	p, err := localProfile(c.Profiles, -1, name, path)
	if err != nil {
		return err
	}
	var id [12]byte
	if _, err := rand.Read(id[:]); err != nil {
		return err
	}
	p.ID = hex.EncodeToString(id[:])
	c.Profiles = append(slices.Clip(c.Profiles), p)
	if c.Selected == "" {
		c.Selected = p.ID
	}
	return nil
}

// EditLocal retains the profile identity and selection when its path changes.
func EditLocal(c *settings.Config, index int, name, path string) error {
	if index < 0 || index >= len(c.Profiles) {
		return errors.New("profile does not exist")
	}
	if c.Profiles[index].SubscriptionID != "" {
		return errors.New("edit the subscription to change this profile")
	}
	p, err := localProfile(c.Profiles, index, name, path)
	if err != nil {
		return err
	}
	c.Profiles = slices.Clone(c.Profiles)
	c.Profiles[index].Name, c.Profiles[index].Path = p.Name, p.Path
	return nil
}

func localProfile(
	profiles []settings.Profile,
	editing int,
	name, path string,
) (settings.Profile, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return settings.Profile{}, errors.New("enter a profile name")
	}
	if path == "" {
		return settings.Profile{}, errors.New("enter an Xray config path")
	}
	path, err := filepath.Abs(settings.ExpandPath(path))
	if err != nil {
		return settings.Profile{}, err
	}
	if _, err := engine.Inspect(path); err != nil {
		return settings.Profile{}, err
	}
	for i, p := range profiles {
		if i != editing && p.Path == path {
			return settings.Profile{}, errors.New("this config is already in Profiles")
		}
	}
	return settings.Profile{Name: name, Engine: "xray", Path: path}, nil
}

// Remove drops a local reference or the whole subscription that owns a node.
// It leaves original and generated files in place.
func Remove(c *settings.Config, index int) error {
	if index < 0 || index >= len(c.Profiles) {
		return errors.New("profile does not exist")
	}
	source := c.Profiles[index].SubscriptionID
	c.Profiles = slices.Clone(c.Profiles)
	if source == "" {
		c.Profiles = slices.Delete(c.Profiles, index, index+1)
	} else {
		c.Subscriptions = slices.DeleteFunc(
			slices.Clone(c.Subscriptions),
			func(s settings.Subscription) bool {
				return s.ID == source
			},
		)
		c.Profiles = slices.DeleteFunc(c.Profiles, func(p settings.Profile) bool {
			return p.SubscriptionID == source
		})
	}
	if _, ok := c.Active(); !ok {
		c.Selected = ""
		if len(c.Profiles) > 0 {
			c.Selected = c.Profiles[0].ID
		}
	}
	return nil
}
