-- Optional storage for the world-one bot scheduler. Apply as the schema owner.
BEGIN;
SET LOCAL lock_timeout='3s';
CREATE TABLE public.bartz_party_memory (
    leader integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
    member integer NOT NULL REFERENCES public.interlude_characters(object_id) ON DELETE CASCADE,
    samples integer NOT NULL CHECK (samples BETWEEN 1 AND 24),
    average double precision NOT NULL CHECK (average BETWEEN -1 AND 1),
    revision bigint NOT NULL CHECK (revision > 0),
    PRIMARY KEY (leader,member),
    CHECK (leader <> member)
);
CREATE INDEX bartz_party_memory_member ON public.bartz_party_memory(member);
CREATE INDEX bartz_party_memory_recent ON public.bartz_party_memory(revision DESC);
REVOKE ALL ON public.bartz_party_memory FROM PUBLIC;
GRANT SELECT, INSERT, UPDATE, DELETE ON public.bartz_party_memory TO l2solo_game;
COMMIT;
