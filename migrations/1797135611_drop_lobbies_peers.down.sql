CREATE INDEX CONCURRENTLY IF NOT EXISTS lobbies_peers ON public.lobbies USING gin (peers);
