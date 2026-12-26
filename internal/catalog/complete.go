package catalog

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/victor141516/Nestrr/internal/store"
)

type company struct {
	ID            int    `json:"id"`
	Name          string `json:"name"`
	LogoPath      string `json:"logo_path"`
	OriginCountry string `json:"origin_country"`
}

func storedCompanies(companies []company) []store.Company {
	stored := make([]store.Company, 0, len(companies))
	for _, c := range companies {
		if name := strings.TrimSpace(c.Name); c.ID > 0 && name != "" {
			stored = append(stored, store.Company{TMDBID: c.ID, Name: name, LogoPath: strings.TrimSpace(c.LogoPath), OriginCountry: strings.TrimSpace(c.OriginCountry)})
		}
	}
	return stored
}

// person is somebody in the results of a search or in the credits of a title,
// where they also have a role.
type person struct {
	ID                 int     `json:"id"`
	Name               string  `json:"name"`
	ProfilePath        string  `json:"profile_path"`
	KnownForDepartment string  `json:"known_for_department"`
	Popularity         float64 `json:"popularity"`
	Adult              bool    `json:"adult"`
	CreditID           string  `json:"credit_id"`
	Department         string  `json:"department"`
	Job                string  `json:"job"`
	Character          string  `json:"character"`
	Order              int     `json:"order"`
}

func (p person) valid() bool { return p.ID > 0 && strings.TrimSpace(p.Name) != "" }

func (p person) stored() store.Person {
	return store.Person{
		TMDBID: p.ID, Name: strings.TrimSpace(p.Name), ProfilePath: strings.TrimSpace(p.ProfilePath),
		KnownForDepartment: strings.TrimSpace(p.KnownForDepartment), Popularity: p.Popularity, Adult: p.Adult,
	}
}

type credits struct {
	Cast []person `json:"cast"`
	Crew []person `json:"crew"`
}

// cast collects the credits of a title and the people in them.
type cast struct {
	people  map[int]store.Person
	credits []store.MediaCredit
}

func (c *cast) add(kind, key string, p person) {
	if !p.valid() {
		return
	}
	if p.KnownForDepartment == "" {
		p.KnownForDepartment = p.Department
		if kind == "cast" {
			p.KnownForDepartment = "Acting"
		}
	}
	if key == "" {
		key = fmt.Sprintf("%s:%d:%s:%s:%d", kind, p.ID, p.Job, p.Character, p.Order)
	}
	c.people[p.ID] = p.stored()
	c.credits = append(c.credits, store.MediaCredit{CreditKey: key, PersonTMDBID: p.ID, CreditKind: kind, Department: p.Department, Job: p.Job, Character: p.Character, Order: p.Order})
}

func (c credits) collect() cast {
	collected := cast{people: map[int]store.Person{}}
	for _, p := range c.Cast {
		collected.add("cast", strings.TrimSpace(p.CreditID), p)
	}
	for _, p := range c.Crew {
		collected.add("crew", strings.TrimSpace(p.CreditID), p)
	}
	return collected
}

func parseCredits(payload []byte) (cast, error) {
	var document credits
	err := json.Unmarshal(payload, &document)
	return document.collect(), err
}

func parseMovieCompanies(payload []byte) ([]store.Company, error) {
	var document struct {
		Companies []company `json:"production_companies"`
	}
	err := json.Unmarshal(payload, &document)
	return storedCompanies(document.Companies), err
}

// CompleteResources are the parts that a complete document must include.
func CompleteResources(mediaType string) string {
	if mediaType == "tv" {
		return "credits,keywords,translations,content_ratings"
	}
	return "credits,keywords,translations,release_dates"
}

// ParseComplete reads the document of the TMDB detail endpoint of a title. It
// rejects anything else, since only that belongs in the canonical catalogue.
func ParseComplete(mediaType string, id int, payload []byte) (store.CompleteMedia, error) {
	var document struct {
		Document
		BackdropPath string        `json:"backdrop_path"`
		Genres       []store.Genre `json:"genres"`
		Companies    []company     `json:"production_companies"`
		CreatedBy    []person      `json:"created_by"`
		Credits      credits       `json:"credits"`
		Keywords     struct {
			OfMovie []store.Keyword `json:"keywords"`
			OfShow  []store.Keyword `json:"results"`
		} `json:"keywords"`
	}
	if mediaType != "movie" && mediaType != "tv" {
		return store.CompleteMedia{}, fmt.Errorf("unsupported media type %q", mediaType)
	}
	if err := json.Unmarshal(payload, &document); err != nil {
		return store.CompleteMedia{}, fmt.Errorf("decode complete TMDB %s document: %w", mediaType, err)
	}
	if document.ID <= 0 || document.ID != id {
		return store.CompleteMedia{}, fmt.Errorf("complete TMDB %s document has unexpected id %d", mediaType, document.ID)
	}
	title, originalTitle, released := document.Title, document.OriginalTitle, document.ReleaseDate
	keywords := document.Keywords.OfMovie
	if mediaType == "tv" {
		title, originalTitle, released = document.Name, document.OriginalName, document.FirstAirDate
		keywords = document.Keywords.OfShow
	}
	if strings.TrimSpace(title) == "" {
		return store.CompleteMedia{}, fmt.Errorf("complete TMDB %s document %d has no title", mediaType, id)
	}

	collected := document.Credits.collect()
	for index, creator := range document.CreatedBy {
		creator.Department, creator.Job, creator.Order = "Production", "Creator", index
		collected.add("crew", store.CreatorCreditKey(creator.ID), creator)
	}
	complete := store.CompleteMedia{
		People: slices.Collect(maps.Values(collected.people)), Credits: collected.credits,
		Companies: storedCompanies(document.Companies), Genres: document.Genres, Keywords: keywords,
	}
	features, err := json.Marshal(featuresOf(complete))
	if err != nil {
		return store.CompleteMedia{}, err
	}
	complete.Catalog = store.CatalogMedia{
		CatalogKey: store.CatalogKey{MediaType: mediaType, TMDBID: id}, Payload: payload, Features: features,
		Title: title, OriginalTitle: originalTitle, Overview: document.Overview,
		PosterPath: document.PosterPath, BackdropPath: document.BackdropPath, ReleaseDate: released,
		VoteAverage: document.VoteAverage, VoteCount: document.VoteCount, Popularity: document.Popularity,
	}
	return complete, nil
}

// billedCast is how many actors characterize a title.
const billedCast = 20

func featuresOf(media store.CompleteMedia) store.CatalogFeatures {
	features := store.CatalogFeatures{}
	add := func(ids *[]int, id int) {
		if id > 0 && !slices.Contains(*ids, id) {
			*ids = append(*ids, id)
		}
	}
	for _, genre := range media.Genres {
		add(&features.Genres, genre.ID)
	}
	for _, keyword := range media.Keywords {
		add(&features.Keywords, keyword.ID)
	}
	for _, c := range media.Companies {
		add(&features.Companies, c.TMDBID)
	}
	for _, credit := range media.Credits {
		switch {
		case credit.CreditKind == "cast" && credit.Order < billedCast:
			add(&features.Cast, credit.PersonTMDBID)
		case strings.EqualFold(credit.Job, "Director"), credit.Job == "Creator":
			add(&features.Directors, credit.PersonTMDBID)
		}
	}
	return features
}
