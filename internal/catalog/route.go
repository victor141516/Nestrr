package catalog

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/victor141516/Nestrr/internal/store"
)

// Route is one of the TMDB operations that clients may use.
type Route struct {
	Path string
	// Kind and ID identify the stored document of the title, season or episode.
	Kind string
	ID   int
	// Detail tells whether the operation returns that document itself.
	Detail bool
	// Resource is the last part of an operation about a title, like credits.
	Resource string
}

var supported = regexp.MustCompile(`^(search/(movie|tv)|discover/(movie|tv)|genre/(movie|tv)/list|configuration/countries|certification/movie/list|(movie|tv)/\d+/(recommendations|keywords|credits)|collection/\d+(/recommendations)?|(movie|tv)/\d+|tv/\d+/season/\d+(/episode/\d+)?)$`)

func ParseRoute(path string) (Route, bool) {
	if !supported.MatchString(path) {
		return Route{}, false
	}
	route := Route{Path: path}
	parts := strings.Split(path, "/")
	number := func(i int) int {
		value, _ := strconv.Atoi(parts[i])
		return value
	}
	switch parts[0] {
	case "movie", "tv", "collection":
		route.Kind, route.ID, route.Detail = parts[0], number(1), len(parts) == 2
	default:
		return route, true
	}
	switch len(parts) {
	case 3:
		route.Resource = parts[2]
	case 4:
		route.Kind, route.ID, route.Detail = "season", store.SeasonMetadataID(number(1), number(3)), true
	case 6:
		route.Kind, route.ID, route.Detail = "episode", store.EpisodeMetadataID(number(1), number(3), number(5)), true
	}
	return route, true
}
