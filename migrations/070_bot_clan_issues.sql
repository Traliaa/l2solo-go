-- +goose Up
SET LOCAL lock_timeout='3s';
-- World 1 only. History must survive consumption of the stack and changes
-- in clan membership. No old inventory is eligible without a new receipt.
CREATE TABLE public.bot_clan_issues (
 actor integer NOT NULL CHECK(actor>0),
 owner_name text NOT NULL CHECK(owner_name<>''),
 leader integer NOT NULL CHECK(leader>0 AND leader<>actor),
 clan_name text NOT NULL CHECK(clan_name<>''),
 member_1 integer NOT NULL CHECK(member_1>0),
 member_2 integer NOT NULL CHECK(member_2>0),
 member_3 integer NOT NULL CHECK(member_3>0),
 owner_1 text NOT NULL, owner_2 text NOT NULL, owner_3 text NOT NULL,
 item_id integer NOT NULL CHECK(item_id IN
    (1060,1835,1463,1464,1465,1466,1467,2509,2510,2511,2512,2513,2514,17,1341,1342,1343,1344,1345)),
 object_id integer NOT NULL CHECK(object_id>0),
 initial_quantity integer NOT NULL CHECK(initial_quantity=0),
 issued integer NOT NULL CHECK(issued BETWEEN 1 AND CASE WHEN item_id=1060 THEN 20 ELSE 100 END),
 issued_at timestamptz NOT NULL,
 returned integer NOT NULL DEFAULT 0,
 returned_at timestamptz,
 PRIMARY KEY(actor,issued_at),
 UNIQUE(actor,object_id),
 CHECK(member_1<>member_2 AND member_2<>member_3 AND member_1<>member_3),
 CHECK(actor IN (member_1,member_2,member_3) AND leader IN (member_1,member_2,member_3)),
 CHECK((returned=0 AND returned_at IS NULL) OR
       (returned>0 AND returned<=issued-CASE WHEN item_id=1060 THEN 10 ELSE 50 END
        AND returned_at IS NOT NULL AND returned_at>=issued_at+interval '5 minutes'
        AND returned_at<issued_at+interval '30 minutes'))
);
REVOKE ALL ON public.bot_clan_issues FROM PUBLIC;
-- +goose StatementBegin
DO $$
DECLARE r text;
BEGIN
 FOR r IN SELECT rolname FROM pg_roles WHERE rolname IN ('soloapp','l2solo_web','sologin','l2solo_game') LOOP
  EXECUTE format('REVOKE ALL ON public.bot_clan_issues FROM %I',r);
  IF r IN ('sologin','l2solo_game') THEN
   EXECUTE format('GRANT SELECT, INSERT, UPDATE(returned,returned_at) ON public.bot_clan_issues TO %I',r);
  END IF;
 END LOOP;
END $$;
-- +goose StatementEnd

-- +goose Down
SET LOCAL lock_timeout='3s';
-- +goose StatementBegin
DO $$
BEGIN
 LOCK TABLE public.bot_clan_issues IN ACCESS EXCLUSIVE MODE;
 IF EXISTS(SELECT FROM public.bot_clan_issues) THEN RAISE EXCEPTION 'Archive clan issue history before downgrade'; END IF;
 DROP TABLE public.bot_clan_issues;
END $$;
-- +goose StatementEnd
