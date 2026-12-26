package store

const schema = `
CREATE TABLE IF NOT EXISTS users (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 username TEXT NOT NULL COLLATE NOCASE UNIQUE,
 password_hash TEXT NOT NULL,
 is_admin INTEGER NOT NULL DEFAULT 0,
 language TEXT NOT NULL DEFAULT 'en-US',
 accent_color TEXT NOT NULL DEFAULT '#ff624f',
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS one_administrator ON users(is_admin) WHERE is_admin=1;
CREATE TABLE IF NOT EXISTS refresh_sessions (
 id TEXT PRIMARY KEY,
 token_hash TEXT NOT NULL UNIQUE,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 actor_admin_id INTEGER REFERENCES users(id) ON DELETE CASCADE,
 expires_at TEXT NOT NULL,
 revoked_at TEXT,
 created_at TEXT NOT NULL,
 rotated_from TEXT
);
CREATE TABLE IF NOT EXISTS audit_log (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 actor_user_id INTEGER,
 target_user_id INTEGER,
 action TEXT NOT NULL,
 details TEXT NOT NULL DEFAULT '{}',
 occurred_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS http_cache (
 cache_key TEXT PRIMARY KEY,
 status INTEGER NOT NULL,
 content_type TEXT NOT NULL,
 body BLOB NOT NULL,
 fetched_at TEXT NOT NULL,
 expires_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS metadata (
 media_type TEXT NOT NULL,
 tmdb_id INTEGER NOT NULL,
 language TEXT NOT NULL,
 payload BLOB NOT NULL,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,tmdb_id,language)
);
CREATE TABLE IF NOT EXISTS people (
 tmdb_id INTEGER PRIMARY KEY,
 name TEXT NOT NULL,
 normalized_name TEXT NOT NULL,
 profile_path TEXT NOT NULL DEFAULT '',
 known_for_department TEXT NOT NULL DEFAULT '',
 popularity REAL NOT NULL DEFAULT 0,
 adult INTEGER NOT NULL DEFAULT 0,
 updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS people_normalized_name ON people(normalized_name);
CREATE TABLE IF NOT EXISTS media_credits (
 media_type TEXT NOT NULL,
 media_tmdb_id INTEGER NOT NULL,
 credit_key TEXT NOT NULL,
 person_tmdb_id INTEGER NOT NULL REFERENCES people(tmdb_id) ON DELETE CASCADE,
 credit_kind TEXT NOT NULL,
 department TEXT NOT NULL DEFAULT '',
 job TEXT NOT NULL DEFAULT '',
 character_name TEXT NOT NULL DEFAULT '',
 billing_order INTEGER NOT NULL DEFAULT 0,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,media_tmdb_id,credit_key)
);
CREATE INDEX IF NOT EXISTS media_credits_person ON media_credits(person_tmdb_id,media_type,credit_kind,job,media_tmdb_id);
CREATE INDEX IF NOT EXISTS media_credits_media ON media_credits(media_type,media_tmdb_id);
CREATE INDEX IF NOT EXISTS media_credits_rank_cast ON media_credits(media_type,person_tmdb_id,media_tmdb_id) WHERE credit_kind='cast' AND billing_order<20;
CREATE INDEX IF NOT EXISTS media_credits_rank_director ON media_credits(media_type,person_tmdb_id,media_tmdb_id) WHERE credit_kind='crew' AND job IN ('Director','Creator');
CREATE TABLE IF NOT EXISTS person_searches (
 normalized_query TEXT NOT NULL,
 language TEXT NOT NULL,
 fetched_at TEXT NOT NULL,
 PRIMARY KEY(normalized_query,language)
);
CREATE TABLE IF NOT EXISTS person_search_results (
 normalized_query TEXT NOT NULL,
 language TEXT NOT NULL,
 person_tmdb_id INTEGER NOT NULL REFERENCES people(tmdb_id) ON DELETE CASCADE,
 result_order INTEGER NOT NULL,
 PRIMARY KEY(normalized_query,language,person_tmdb_id),
 FOREIGN KEY(normalized_query,language) REFERENCES person_searches(normalized_query,language) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS person_search_results_order ON person_search_results(normalized_query,language,result_order);
CREATE TABLE IF NOT EXISTS companies (
 tmdb_id INTEGER PRIMARY KEY,
 name TEXT NOT NULL,
 normalized_name TEXT NOT NULL,
 logo_path TEXT NOT NULL DEFAULT '',
 origin_country TEXT NOT NULL DEFAULT '',
 updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS companies_normalized_name ON companies(normalized_name);
CREATE TABLE IF NOT EXISTS media_companies (
 media_type TEXT NOT NULL,
 media_tmdb_id INTEGER NOT NULL,
 company_tmdb_id INTEGER NOT NULL REFERENCES companies(tmdb_id) ON DELETE CASCADE,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,media_tmdb_id,company_tmdb_id)
);
CREATE INDEX IF NOT EXISTS media_companies_company ON media_companies(company_tmdb_id,media_type,media_tmdb_id);
CREATE INDEX IF NOT EXISTS media_companies_media ON media_companies(media_type,media_tmdb_id);
CREATE TABLE IF NOT EXISTS genres (
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 tmdb_id INTEGER NOT NULL,
 PRIMARY KEY(media_type,tmdb_id)
);
CREATE TABLE IF NOT EXISTS genre_names (
 media_type TEXT NOT NULL,
 genre_tmdb_id INTEGER NOT NULL,
 language TEXT NOT NULL,
 name TEXT NOT NULL,
 normalized_name TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,genre_tmdb_id,language),
 FOREIGN KEY(media_type,genre_tmdb_id) REFERENCES genres(media_type,tmdb_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS genre_names_lookup ON genre_names(language,normalized_name,media_type,genre_tmdb_id);
CREATE TABLE IF NOT EXISTS media_genres (
 media_type TEXT NOT NULL,
 media_tmdb_id INTEGER NOT NULL,
 genre_tmdb_id INTEGER NOT NULL,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,media_tmdb_id,genre_tmdb_id),
 FOREIGN KEY(media_type,genre_tmdb_id) REFERENCES genres(media_type,tmdb_id) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS media_genres_genre ON media_genres(media_type,genre_tmdb_id,media_tmdb_id);
CREATE INDEX IF NOT EXISTS media_genres_media ON media_genres(media_type,media_tmdb_id,genre_tmdb_id);
CREATE TABLE IF NOT EXISTS keywords (
 tmdb_id INTEGER PRIMARY KEY,
 name TEXT NOT NULL DEFAULT '',
 normalized_name TEXT NOT NULL DEFAULT '',
 updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS keywords_normalized_name ON keywords(normalized_name,tmdb_id);
CREATE TABLE IF NOT EXISTS media_keywords (
 media_type TEXT NOT NULL,
 media_tmdb_id INTEGER NOT NULL,
 keyword_tmdb_id INTEGER NOT NULL REFERENCES keywords(tmdb_id) ON DELETE CASCADE,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,media_tmdb_id,keyword_tmdb_id)
);
CREATE INDEX IF NOT EXISTS media_keywords_keyword ON media_keywords(media_type,keyword_tmdb_id,media_tmdb_id);
CREATE INDEX IF NOT EXISTS media_keywords_media ON media_keywords(media_type,media_tmdb_id,keyword_tmdb_id);
CREATE TABLE IF NOT EXISTS company_searches (
 normalized_query TEXT NOT NULL,
 language TEXT NOT NULL,
 fetched_at TEXT NOT NULL,
 PRIMARY KEY(normalized_query,language)
);
CREATE TABLE IF NOT EXISTS company_search_results (
 normalized_query TEXT NOT NULL,
 language TEXT NOT NULL,
 company_tmdb_id INTEGER NOT NULL REFERENCES companies(tmdb_id) ON DELETE CASCADE,
 result_order INTEGER NOT NULL,
 PRIMARY KEY(normalized_query,language,company_tmdb_id),
 FOREIGN KEY(normalized_query,language) REFERENCES company_searches(normalized_query,language) ON DELETE CASCADE
);
CREATE INDEX IF NOT EXISTS company_search_results_order ON company_search_results(normalized_query,language,result_order);
CREATE TABLE IF NOT EXISTS external_ratings (
 media_type TEXT NOT NULL,
 tmdb_id INTEGER NOT NULL,
 rotten_tomatoes_score INTEGER NOT NULL DEFAULT 0,
 found INTEGER NOT NULL DEFAULT 0,
 provider TEXT NOT NULL DEFAULT '',
 fetched_at TEXT NOT NULL,
 PRIMARY KEY(media_type,tmdb_id)
);
CREATE TABLE IF NOT EXISTS image_assets (
 source_url TEXT PRIMARY KEY,
 local_name TEXT NOT NULL UNIQUE,
 content_type TEXT NOT NULL,
 fetched_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS progress (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 media_type TEXT NOT NULL,
 tmdb_id INTEGER NOT NULL,
 show_tmdb_id INTEGER NOT NULL DEFAULT 0,
 season_number INTEGER NOT NULL DEFAULT 0,
 episode_number INTEGER NOT NULL DEFAULT 0,
 position_seconds REAL NOT NULL DEFAULT 0,
 duration_seconds REAL NOT NULL DEFAULT 0,
 watched INTEGER NOT NULL DEFAULT 0,
 watched_at TEXT,
 audio_language TEXT,
 audio_title TEXT,
 subtitle_language TEXT,
 subtitle_title TEXT,
 subtitles_enabled INTEGER NOT NULL DEFAULT 0,
 last_event_id TEXT,
 last_session_id TEXT,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(user_id,media_type,tmdb_id)
);
CREATE UNIQUE INDEX IF NOT EXISTS progress_event_id ON progress(user_id,last_event_id) WHERE last_event_id IS NOT NULL;
CREATE TABLE IF NOT EXISTS media_lists (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 system_key TEXT,
 name TEXT NOT NULL COLLATE NOCASE,
 color TEXT NOT NULL,
 icon TEXT NOT NULL,
 created_at TEXT NOT NULL,
 updated_at TEXT NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS media_lists_system_key ON media_lists(user_id,system_key) WHERE system_key IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS media_lists_custom_name ON media_lists(user_id,name) WHERE system_key IS NULL;
CREATE TABLE IF NOT EXISTS media_list_items (
 list_id INTEGER NOT NULL REFERENCES media_lists(id) ON DELETE CASCADE,
 media_type TEXT NOT NULL,
 tmdb_id INTEGER NOT NULL,
 title TEXT NOT NULL DEFAULT '',
 original_title TEXT NOT NULL DEFAULT '',
 overview TEXT NOT NULL DEFAULT '',
 poster_path TEXT NOT NULL DEFAULT '',
 release_date TEXT NOT NULL DEFAULT '',
 vote_average REAL NOT NULL DEFAULT 0,
 vote_count INTEGER NOT NULL DEFAULT 0,
 popularity REAL NOT NULL DEFAULT 0,
 runtime INTEGER NOT NULL DEFAULT 0,
 added_at TEXT NOT NULL,
 PRIMARY KEY(list_id,media_type,tmdb_id)
);
CREATE INDEX IF NOT EXISTS media_list_items_added ON media_list_items(list_id,added_at DESC);
CREATE INDEX IF NOT EXISTS media_list_items_media ON media_list_items(media_type,tmdb_id,list_id);
CREATE TABLE IF NOT EXISTS torrent_associations (
 user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
 media_type TEXT NOT NULL,
 tmdb_id INTEGER NOT NULL,
 info_hash TEXT NOT NULL,
 category TEXT NOT NULL,
 created_at TEXT NOT NULL,
 PRIMARY KEY(user_id,media_type,tmdb_id,info_hash)
);
CREATE TABLE IF NOT EXISTS catalog_media (
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 tmdb_id INTEGER NOT NULL,
 payload BLOB NOT NULL,
 features BLOB NOT NULL,
 title TEXT NOT NULL DEFAULT '',
 original_title TEXT NOT NULL DEFAULT '',
 overview TEXT NOT NULL DEFAULT '',
 poster_path TEXT NOT NULL DEFAULT '',
 backdrop_path TEXT NOT NULL DEFAULT '',
 release_date TEXT NOT NULL DEFAULT '',
 vote_average REAL NOT NULL DEFAULT 0,
 vote_count INTEGER NOT NULL DEFAULT 0,
 popularity REAL NOT NULL DEFAULT 0,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,tmdb_id)
);
CREATE INDEX IF NOT EXISTS catalog_media_rating ON catalog_media(media_type,vote_average DESC,vote_count DESC);
CREATE TABLE IF NOT EXISTS catalog_media_titles (
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 media_tmdb_id INTEGER NOT NULL,
 source TEXT NOT NULL CHECK(source IN ('catalog','metadata')),
 language TEXT NOT NULL DEFAULT '',
 title TEXT NOT NULL,
 normalized_title TEXT NOT NULL,
 PRIMARY KEY(media_type,media_tmdb_id,source,language,title)
);
CREATE INDEX IF NOT EXISTS catalog_media_titles_lookup ON catalog_media_titles(media_type,normalized_title,media_tmdb_id);
CREATE VIRTUAL TABLE IF NOT EXISTS catalog_media_titles_fts USING fts5(
 normalized_title,
 media_type UNINDEXED,
 media_tmdb_id UNINDEXED,
 source UNINDEXED,
 language UNINDEXED,
 title UNINDEXED,
 tokenize='trigram'
);
CREATE TABLE IF NOT EXISTS recommendation_candidates (
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 tmdb_id INTEGER NOT NULL,
 status TEXT NOT NULL DEFAULT 'pending',
 attempts INTEGER NOT NULL DEFAULT 0,
 last_error TEXT NOT NULL DEFAULT '',
 discovered_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,tmdb_id)
);
CREATE INDEX IF NOT EXISTS recommendation_candidates_status ON recommendation_candidates(status,attempts,discovered_at);
CREATE TABLE IF NOT EXISTS recommendation_discovery_cursors (
 media_type TEXT NOT NULL CHECK(media_type IN ('movie','tv')),
 signal_type TEXT NOT NULL,
 signal_id INTEGER NOT NULL,
 sort_by TEXT NOT NULL,
 next_page INTEGER NOT NULL DEFAULT 1,
 updated_at TEXT NOT NULL,
 PRIMARY KEY(media_type,signal_type,signal_id,sort_by)
);
CREATE TABLE IF NOT EXISTS recommendation_runs (
 id INTEGER PRIMARY KEY AUTOINCREMENT,
 state TEXT NOT NULL,
 payload BLOB NOT NULL,
 started_at TEXT NOT NULL,
 updated_at TEXT NOT NULL,
 finished_at TEXT
);
CREATE TABLE IF NOT EXISTS app_state (key TEXT PRIMARY KEY, value TEXT NOT NULL);
`
