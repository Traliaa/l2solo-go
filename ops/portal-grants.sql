-- Run after migration 059 for a dedicated role, never as the panel role.
GRANT CONNECT ON DATABASE l2solo TO l2solo_portal;
GRANT USAGE ON SCHEMA public TO l2solo_portal;
GRANT SELECT (id,name,address,port,online,chronicle,wanted,command_revision,runtime_state,reported_at)
 ON public.game_servers TO l2solo_portal;
GRANT SELECT (username), INSERT (username,password_hash)
 ON public.player_accounts TO l2solo_portal;
GRANT INSERT (actor,action,target) ON public.directory_events TO l2solo_portal;
GRANT SELECT, INSERT ON public.player_identities TO l2solo_portal;
