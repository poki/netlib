CREATE INDEX CONCURRENTLY IF NOT EXISTS lobbies_public_player_count_oldest ON public.lobbies
    (game, (COALESCE(array_length(peers, 1), 0)), created_at, code)
    WHERE public;
