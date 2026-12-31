-- Moomoo Milk and balls, used up on requests.
--
-- now() stands still inside a test's transaction, so a shift is started 40
-- hours back and usage written for the hours after that, as in the
-- workplaces test. Whether a client gives an egg is drawn at random, so a
-- ball is tested by handing over balls until one does, and the odds by
-- drawing them many times.

begin;

create extension if not exists pgtap with schema extensions;
set search_path = extensions, public;

select plan(72);

insert into auth.users (id, email) values
  ('00000000-0000-0000-0000-00000000000a', 'a@test.local');

insert into public.devices (id, user_id, name, api_key_hash) values
  ('11111111-1111-1111-1111-111111111111', '00000000-0000-0000-0000-00000000000a', 'laptop',
   sha256('key-a'::bytea));

create function pg_temp.as_person() returns void language sql as $$
  select set_config('role', 'authenticated', true),
         set_config('request.jwt.claims',
                    json_build_object('sub', '00000000-0000-0000-0000-00000000000a', 'role', 'authenticated')::text, true);
$$;

create function pg_temp.workplace(n integer) returns uuid language sql security definer as $$
  select id from public.coder_workplaces
   where user_id = '00000000-0000-0000-0000-00000000000a' and slot = n;
$$;

create function pg_temp.place(n integer) returns jsonb language sql as $$
  select w from jsonb_array_elements(public.work() -> 'workplaces') w where w ->> 'id' = pg_temp.workplace(n)::text;
$$;

create function pg_temp.bag(item text) returns integer language sql security definer as $$
  select coalesce((select quantity from public.coder_bag
                    where user_id = '00000000-0000-0000-0000-00000000000a' and item_id = item), 0);
$$;

create function pg_temp.request_egg() returns uuid language sql security definer as $$
  select id from public.coder_companions
   where user_id = '00000000-0000-0000-0000-00000000000a' and egg_kind = 'request';
$$;

select pg_temp.as_person();
select public.start_game();
reset role;

-- Three active hours, 40 to 38 hours ago, all over.
insert into public.usage_rollups (user_id, device_id, provider, hour_bucket, tokens)
select '00000000-0000-0000-0000-00000000000a', '11111111-1111-1111-1111-111111111111', 'claude_code',
       date_trunc('hour', now(), 'UTC') + make_interval(hours => n - 40), 1000
  from generate_series(0, 2) n;

-- Machop, Fighting, on a Normal request three hours in; the rest empty, and
-- the second for Gyarados, shiny.
update public.coder_workplaces set client_id = 19, task_id = 'errands', is_shiny = false, emptied_at = null
 where user_id = '00000000-0000-0000-0000-00000000000a';
with c as (
  insert into public.coder_companions (user_id, species_id, egg_kind, is_shiny, hatched_at, level)
  values ('00000000-0000-0000-0000-00000000000a', 66, 'national', false, now(), 50)
  returning id
)
update public.coder_workplaces w
   set companion_id = c.id, assigned_at = now() - interval '40 hours'
  from c
 where w.slot = 1 and w.user_id = '00000000-0000-0000-0000-00000000000a';
update public.coder_workplaces set client_id = 130, is_shiny = true
 where slot = 2 and user_id = '00000000-0000-0000-0000-00000000000a';
insert into public.coder_point_entries (user_id, points, reason)
values ('00000000-0000-0000-0000-00000000000a', 100000, 'bonus');
select pg_temp.as_person();


-- ------------------------------------------------------------
-- The shop
-- ------------------------------------------------------------
select set_eq(
  $$ select id || ' ' || price from public.coder_shop_items where for_requests $$,
  array['poke-ball 500', 'great-ball 750', 'ultra-ball 1000', 'moomoo-milk 100'],
  'the shop sells three balls and Moomoo Milk for requests');
select is(public.work() -> 'tools' -> 'milk' ->> 'quantity', '0', 'work() says how much milk there is');
select is((select jsonb_agg(b ->> 'id') from jsonb_array_elements(public.work() -> 'tools' -> 'balls') b),
  '["poke-ball", "great-ball", "ultra-ball"]'::jsonb, 'and every ball, the commonest first');


-- ------------------------------------------------------------
-- Moomoo Milk
-- ------------------------------------------------------------
select is(public.use_milk(pg_temp.workplace(1)), '{"outcome": "no_milk"}'::jsonb, 'milk has to be bought first');
select public.buy('moomoo-milk');
select is(public.use_milk(pg_temp.workplace(3)), '{"outcome": "empty"}'::jsonb,
  'it is for a Pokémon at work');
select is(pg_temp.bag('moomoo-milk'), 1, 'and is not spent on nobody');
select is(public.use_milk(pg_temp.workplace(1)), '{"outcome": "drunk", "hours_left": 3}'::jsonb,
  'it takes two hours off: eight, less three worked and two drunk, leaves three');
select is(pg_temp.bag('moomoo-milk'), 0, 'and is used up');
select is(pg_temp.place(1) -> 'milk_hours', '2'::jsonb, 'work() says what the milk took off');
select is(pg_temp.place(1) -> 'worker' -> 'hours', '3'::jsonb, 'beside the hours worked');
select is(public.settle(pg_temp.workplace(1)), '{"outcome": "not_ready"}'::jsonb, 'five of eight is not a shift');

select public.buy('moomoo-milk');
select public.buy('moomoo-milk');
select public.buy('moomoo-milk');
select is(public.use_milk(pg_temp.workplace(1)), '{"outcome": "drunk", "hours_left": 1}'::jsonb,
  'milk can be given again and again');
select is(public.use_milk(pg_temp.workplace(1)), '{"outcome": "drunk", "hours_left": 0}'::jsonb,
  'with one hour left it ends the shift, the other hour lost');
select is(pg_temp.place(1) -> 'milk_hours', '5'::jsonb, 'so it took only the one');
select ok((pg_temp.place(1) -> 'worker' ->> 'can_settle')::boolean, 'and the request is done');
select is(public.use_milk(pg_temp.workplace(1)), '{"outcome": "done"}'::jsonb, 'when done, there is no more to drink');
select is(pg_temp.bag('moomoo-milk'), 1, 'and the milk stays in the bag');
select is(public.settle(pg_temp.workplace(1)) ->> 'points', '160', 'the pay is a whole shift');
select is(pg_temp.place(1) -> 'milk_hours', '0'::jsonb, 'the next client starts without milk');


-- ------------------------------------------------------------
-- Balls
-- ------------------------------------------------------------
select is(public.give_ball(pg_temp.workplace(2), 'fire-stone'), '{"outcome": "not_a_ball"}'::jsonb,
  'only a ball is handed over');
select is(public.give_ball(pg_temp.workplace(2), 'ultra-ball'), '{"outcome": "no_ball"}'::jsonb,
  'and only one in the bag');

reset role;
insert into public.coder_bag (user_id, item_id, quantity)
values ('00000000-0000-0000-0000-00000000000a', 'ultra-ball', 100);
select pg_temp.as_person();

-- Gyarados gives an egg in an Ultra Ball one time in five, so a hundred
-- leave it a chance in five billion of giving none.
create temporary table tries as
select n, public.give_ball(pg_temp.workplace(2), 'ultra-ball') ->> 'outcome' as outcome
  from generate_series(1, 100) n;

select is((select count(*)::int from tries where outcome = 'egg'), 1, 'a client gives one egg');
-- Either side of the egg may hold no tries at all, which is true too.
select ok((select coalesce(bool_and(outcome = 'hesitated'), true) from tries
            where n < (select n from tries where outcome = 'egg')), 'hesitating until it does');
select ok((select coalesce(bool_and(outcome = 'already_gave'), true) from tries
            where n > (select n from tries where outcome = 'egg')), 'and gives no more after');
select is(pg_temp.bag('ultra-ball'), 100 - (select n::int from tries where outcome = 'egg'),
  'every ball handed over is spent, whatever came of it');
select ok((pg_temp.place(2) ->> 'gave_egg')::boolean, 'work() says the client has given its egg');

reset role;
select results_eq(
  $$ select species_id, egg_kind, is_shiny, ball, egg_from, hatched_at is null
       from public.coder_companions
      where user_id = '00000000-0000-0000-0000-00000000000a' and egg_kind = 'request' $$,
  $$ values (129, 'request', true, 'ultra-ball', 130, true) $$,
  'the egg holds Magikarp, first of the line, shiny as Gyarados, in the Ultra Ball');
select pg_temp.as_person();

select is(public.companion_history(pg_temp.request_egg()) -> 'egg_from' ->> 'ko_name', '갸라도스',
  'its record says who gave it');
select is(
  (select p -> 'ball' ->> 'id' from jsonb_array_elements(public.box() -> 'pokemon') p where (p ->> 'species_id')::int = 66),
  'poke-ball', 'a Pokémon from before is in a Poké Ball');

select is(
  (select e -> 'ball' ->> 'id' from jsonb_array_elements(public.box() -> 'eggs') e
    where e ->> 'id' = pg_temp.request_egg()::text),
  'ultra-ball', 'the egg says which ball it is in');
select is(
  (select jsonb_agg(distinct e -> 'ball' ->> 'id') from jsonb_array_elements(public.box() -> 'eggs') e
    where e ->> 'id' <> pg_temp.request_egg()::text),
  '["poke-ball"]'::jsonb, 'and any other egg is in a Poké Ball');

-- Hatched, the Pokémon keeps the ball and the shininess.
reset role;
update public.coder_companions c
   set egg_tokens = p.hatch_counter::bigint * g.tokens_per_cycle,
       invested_tokens = p.hatch_counter::bigint * g.tokens_per_cycle
  from public.pokedex_species p, public.coder_settings g
 where c.id = pg_temp.request_egg() and p.id = c.species_id;
select pg_temp.as_person();
select is(public.hatch(pg_temp.request_egg()) ->> 'outcome', 'hatched', 'the egg hatches as any other');
select is(
  (select p -> 'ball' ->> 'id' || ' ' || (p ->> 'is_shiny')
     from jsonb_array_elements(public.box() -> 'pokemon') p where p ->> 'id' = pg_temp.request_egg()::text),
  'ultra-ball true', 'into a shiny Magikarp in its Ultra Ball');

select is(public.reroll(pg_temp.workplace(2)), '{"outcome": "rerolled"}'::jsonb, 'turning the client away');
reset role;
select is((select gave_egg from public.coder_workplaces where id = pg_temp.workplace(2)), false,
  'the next one has an egg to give');

-- Another trainer can do nothing with these requests.
insert into auth.users (id, email) values ('00000000-0000-0000-0000-00000000000b', 'b@test.local');
select set_config('role', 'authenticated', true),
       set_config('request.jwt.claims',
                  json_build_object('sub', '00000000-0000-0000-0000-00000000000b', 'role', 'authenticated')::text, true);
select is(public.use_milk(pg_temp.workplace(1)) || public.give_ball(pg_temp.workplace(1), 'poke-ball'),
  '{"outcome": "not_found"}'::jsonb, 'nobody else can give milk or a ball at another''s request');
select pg_temp.as_person();

select public.reroll(pg_temp.workplace(3));
select is(public.give_ball(pg_temp.workplace(3), 'ultra-ball'), '{"outcome": "not_arrived"}'::jsonb,
  'there is nobody to hand a ball to before the next client comes');


-- ------------------------------------------------------------
-- The odds, as the games have them
-- ------------------------------------------------------------
reset role;
select ok((select avg(public.client_gives_egg(130, 'poke-ball')::int) from generate_series(1, 4000))
            between 0.09 and 0.15,
  'Gyarados, at a capture rate of 45, gives one for a Poké Ball about one time in eight');
select ok((select avg(public.client_gives_egg(129, 'poke-ball')::int) from generate_series(1, 4000))
            between 0.40 and 0.48,
  'Magikarp, at 255, nearly one time in two');
select ok((select avg(public.client_gives_egg(130, 'great-ball')::int) from generate_series(1, 4000))
            > (select avg(public.client_gives_egg(130, 'poke-ball')::int) from generate_series(1, 4000)),
  'and a better ball does better');
select ok((select avg(public.client_gives_egg(150, 'great-ball')::int) from generate_series(1, 100000))
            between 0.0185 and 0.024,
  'even for Mewtwo, at 3, where a Poké Ball gets 1.57% and a Great Ball 2.12%');


-- ------------------------------------------------------------
-- Several at once
-- ------------------------------------------------------------
create temporary table purse as
select public.point_balance('00000000-0000-0000-0000-00000000000a') as points,
       (select count(*) from public.coder_point_entries
         where user_id = '00000000-0000-0000-0000-00000000000a' and reason = 'purchase') as purchases;
grant select on purse to authenticated;
select pg_temp.as_person();

select is(public.buy('great-ball', 30), jsonb_build_object('outcome', 'bought', 'points', (select points from purse) - 22500),
  'thirty Great Balls are bought at once, for thirty times the price');
select is(pg_temp.bag('great-ball'), 30, 'and all go in the bag');
select is(public.buy('great-ball') ->> 'outcome', 'bought', 'with no quantity said, one is bought');
select is(pg_temp.bag('great-ball'), 31, 'and joins the rest');
select is(public.buy('great-ball', 1000), '{"outcome": "not_enough_points"}'::jsonb,
  'more than the points allow are not sold, not even some of them');
select is(
  (select jsonb_agg(distinct public.buy('great-ball', n)) from unnest(array[0, -5, null]) n),
  '[{"outcome": "bad_quantity"}]'::jsonb, 'nor none, nor fewer');
select is(public.buy('kanto-egg', 2) || public.buy('shiny-charm', 2), '{"outcome": "bad_quantity"}'::jsonb,
  'an egg and a Shiny Charm are only bought singly');
select is(pg_temp.bag('great-ball'), 31, 'and what is refused leaves the bag as it was');

reset role;
select is(
  (select array[count(*) - (select purchases from purse), public.point_balance('00000000-0000-0000-0000-00000000000a')]
     from public.coder_point_entries
    where user_id = '00000000-0000-0000-0000-00000000000a' and reason = 'purchase'),
  (select array[2, points - 23250] from purse), 'each purchase is one entry in the points, however many it was');


-- ------------------------------------------------------------
-- The Master Ball, and several balls at once
--
-- What a client does is random, so the balls are made ones that nobody gives
-- an egg for, and later one that everybody does. This comes last, after the
-- odds are tested.
-- ------------------------------------------------------------
select ok((select bool_and(public.client_gives_egg(s.id, 'master-ball'))
             from public.pokedex_species s, generate_series(1, 200)
            where s.capture_rate = (select min(capture_rate) from public.pokedex_species)),
  'whoever is hardest to catch gives an egg for a Master Ball, every time');

update public.coder_balls set catch_rate = catch_rate * 1e-12 where item_id in ('poke-ball', 'great-ball', 'ultra-ball');
update public.coder_workplaces set client_id = 150, is_shiny = false, emptied_at = null, gave_egg = false
 where user_id = '00000000-0000-0000-0000-00000000000a';
insert into public.coder_bag (user_id, item_id, quantity)
select '00000000-0000-0000-0000-00000000000a', v.id, v.n
  from (values ('great-ball', 20), ('ultra-ball', 10)) v (id, n)
on conflict (user_id, item_id) do update set quantity = excluded.quantity;

-- 125 + 45 × 2 + 28 × 3 = 299, one short.
create function pg_temp.one_short() returns void language sql security definer as $$
  delete from public.coder_balls_used where user_id = '00000000-0000-0000-0000-00000000000a';
  insert into public.coder_balls_used (user_id, item_id, quantity) values
    ('00000000-0000-0000-0000-00000000000a', 'poke-ball', 125),
    ('00000000-0000-0000-0000-00000000000a', 'great-ball', 45),
    ('00000000-0000-0000-0000-00000000000a', 'ultra-ball', 28);
$$;
create function pg_temp.used() returns jsonb language sql as $$
  select jsonb_agg(b -> 'used') from jsonb_array_elements(public.work() -> 'tools' -> 'balls') b;
$$;
create function pg_temp.filled() returns integer language sql as $$
  select (public.work() -> 'tools' -> 'master_ball' ->> 'filled')::integer;
$$;

select pg_temp.one_short();
select pg_temp.as_person();
select is(pg_temp.used(), '[125, 45, 28]'::jsonb, 'work() says which balls were used toward the next Master Ball');
select is(pg_temp.filled(), 299, 'a Great Ball counting as two Poké Balls and an Ultra Ball as three');
select is(public.give_ball(pg_temp.workplace(1), 'great-ball'), '{"outcome": "hesitated", "master_balls": 1}'::jsonb,
  'the ball that reaches 300 brings a Master Ball at once');
select is(pg_temp.bag('master-ball'), 1, 'into the bag');
select is(pg_temp.used(), '[0, 0, 0]'::jsonb, 'all 301 are used up, the one over with them');
select is(pg_temp.bag('great-ball'), 19, 'and with no quantity said, one ball is handed over');

reset role;
select pg_temp.one_short();
select pg_temp.as_person();
select is(public.give_ball(pg_temp.workplace(1), 'great-ball', 10), '{"outcome": "hesitated", "master_balls": 1}'::jsonb,
  'ten can be handed over at once');
select is(pg_temp.used(), '[0, 9, 0]'::jsonb, 'and the nine after the one that reached 300 count toward the next');
select is(pg_temp.bag('master-ball'), 2, 'which joins the Master Ball in the bag');
select is(public.give_ball(pg_temp.workplace(3), 'great-ball', 10), '{"outcome": "hesitated", "master_balls": 0}'::jsonb,
  'asked for ten with nine left');
select is(pg_temp.bag('great-ball'), 0, 'it hands over the nine');
select is(pg_temp.filled(), 36, 'which count with the rest, though they went to another client');
select is(
  (select jsonb_agg(distinct public.give_ball(pg_temp.workplace(1), 'ultra-ball', n)) from unnest(array[0, -5, null]) n),
  '[{"outcome": "bad_quantity"}]'::jsonb, 'none and fewer are refused');

reset role;
update public.coder_balls set catch_rate = 255 where item_id = 'ultra-ball';
select pg_temp.as_person();
select is(public.give_ball(pg_temp.workplace(1), 'ultra-ball', 10) ->> 'outcome', 'egg', 'an egg comes of the first of ten');
select is(pg_temp.bag('ultra-ball'), 9, 'and the other nine stay in the bag');
select is(pg_temp.filled(), 39, 'the one that got it counting as any other');
select is(public.give_ball(pg_temp.workplace(3), 'master-ball', 10) ->> 'outcome', 'egg', 'a Master Ball gets an egg');
select is(pg_temp.bag('master-ball'), 1, 'so only one is ever handed over');
select is(pg_temp.filled(), 39, 'and it counts for nothing toward the next');

reset role;
select is((select count(*)::int from public.coder_companions
            where user_id = '00000000-0000-0000-0000-00000000000a' and ball = 'master-ball' and egg_from = 150), 1,
  'the egg is in the Master Ball');
select is(public.master_ball_filled('00000000-0000-0000-0000-00000000000b'), 0,
  'and nobody else is any nearer to one of their own');

select * from finish();
rollback;
