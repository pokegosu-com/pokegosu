-- A Master Ball for the balls a trainer has handed over, and several balls
-- handed over at once.
--
-- A legendary at a capture rate of 3 takes some 64 Poké Balls, and as many may
-- as well bring nothing. Now none is for nothing: every 300 Poké Balls' worth,
-- whoever they went to, brings a Master Ball, which any client gives an egg
-- for. Balls handed over before this were counted nowhere, so everyone starts
-- from none.


-- ============================================================
-- The balance of it, beside the rest in coder_settings.
-- ============================================================
alter table public.coder_settings
  -- How many Poké Balls handed over, or better balls counting as as many,
  -- bring a Master Ball.
  add column master_ball_every integer not null default 300 check (master_ball_every >= 1);

alter table public.coder_settings
  alter column master_ball_every drop default;


-- ============================================================
-- coder_balls.counts_as: how many Poké Balls one counts as toward a Master
-- Ball. That is ahead of the prices, 500, 750 and 1,000 points, as a Poké
-- Ball gets the most eggs for the points: counting by price would leave the
-- better balls with nothing to say for them but fewer tries. A Master Ball
-- counts as none, or it would bring the next one nearer.
--
-- 255 is a Master Ball's bonus in the games' own tables, and enough on its
-- own: no Pokémon's capture rate is under 3, and 3 × 255 ÷ 3 is certain.
-- ============================================================
alter table public.coder_balls
  add column counts_as smallint not null default 0 check (counts_as >= 0);

update public.coder_balls l
   set counts_as = v.counts_as
  from (values ('poke-ball', 1), ('great-ball', 2), ('ultra-ball', 3)) v (item_id, counts_as)
 where l.item_id = v.item_id;

alter table public.coder_balls
  alter column counts_as drop default;

insert into public.coder_balls (item_id, catch_rate, counts_as) values
  ('master-ball', 255, 0);


-- ============================================================
-- coder_balls_used: the balls a trainer has handed over since their last
-- Master Ball, by kind, so the board can say which they were.
-- ============================================================
create table public.coder_balls_used (
  user_id  uuid not null references auth.users on delete cascade,
  item_id  text not null references public.coder_balls,
  quantity integer not null check (quantity > 0),
  primary key (user_id, item_id)
);

revoke all on public.coder_balls_used from anon, authenticated;
alter table public.coder_balls_used enable row level security;


-- ============================================================
-- Helpers. None is granted to anyone.
-- ============================================================

-- How far along a trainer is to their next Master Ball, in Poké Balls.
create function public.master_ball_filled(owner uuid)
returns integer
language sql
stable
set search_path = ''
as $$
  select coalesce(sum(u.quantity * l.counts_as), 0)::integer
    from public.coder_balls_used u
    join public.coder_balls l on l.item_id = u.item_id
   where u.user_id = master_ball_filled.owner;
$$;

revoke execute on function public.master_ball_filled(uuid) from public;


-- ============================================================
-- give_ball — as before, and up to `quantity` balls are handed over one after
-- another, as many as the bag has, until one gets the egg: the rest stay in
-- the bag. Each counts toward a Master Ball, which goes in the bag at once.
-- The ball that reaches it is used up with those before it, whatever it was
-- over by, and only the balls after it count toward the next.
--
--   {"workplace_id": "…", "item_id": "poke-ball", "quantity": 10}
--
--   → {"outcome": "egg", "companion_id": "…", "species": {"ko_name": "고오스", …}, "master_balls": 0}
--   → {"outcome": "hesitated", "master_balls": 1}
--   → {"outcome": "not_found"} | {"outcome": "not_arrived"} | {"outcome": "already_gave"}
--     | {"outcome": "not_a_ball"} | {"outcome": "bad_quantity"} | {"outcome": "no_ball"}
-- ============================================================
drop function public.give_ball(uuid, text);
create function public.give_ball(workplace_id uuid, item_id text, quantity integer default 1)
returns jsonb
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  caller uuid := auth.uid();
  place public.coder_workplaces;
  ball public.coder_balls;
  every integer;
  most integer;
  filled integer;
  handed integer := 0;
  carried integer := 0;
  won integer := 0;
  gave boolean := false;
  egg uuid;
begin
  perform public.lock_trainer(caller);
  select * into place from public.coder_workplaces w
   where w.id = give_ball.workplace_id and w.user_id = caller for update;
  if place.id is null then
    return jsonb_build_object('outcome', 'not_found');
  end if;
  if not public.request_arrived(caller, place.emptied_at) then
    return jsonb_build_object('outcome', 'not_arrived');
  end if;
  if place.gave_egg then
    return jsonb_build_object('outcome', 'already_gave');
  end if;
  select * into ball from public.coder_balls l where l.item_id = give_ball.item_id;
  if ball.item_id is null then
    return jsonb_build_object('outcome', 'not_a_ball');
  end if;
  if give_ball.quantity is null or give_ball.quantity < 1 then
    return jsonb_build_object('outcome', 'bad_quantity');
  end if;
  select least(give_ball.quantity, b.quantity) into most from public.coder_bag b
   where b.user_id = caller and b.item_id = ball.item_id and b.quantity > 0;
  if most is null then
    return jsonb_build_object('outcome', 'no_ball');
  end if;

  select g.master_ball_every into every from public.coder_settings g;
  filled := public.master_ball_filled(caller);
  while handed < most and not gave loop
    handed := handed + 1;
    gave := public.client_gives_egg(place.client_id, ball.item_id);
    if ball.counts_as > 0 then
      filled := filled + ball.counts_as;
      carried := carried + 1;
      if filled >= every then
        won := won + 1;
        filled := 0;
        carried := 0;
      end if;
    end if;
  end loop;

  update public.coder_bag b set quantity = b.quantity - handed
   where b.user_id = caller and b.item_id = ball.item_id;
  if won > 0 then
    delete from public.coder_balls_used u where u.user_id = caller;
    insert into public.coder_bag (user_id, item_id, quantity) values (caller, 'master-ball', won)
    on conflict on constraint coder_bag_pkey do update set quantity = public.coder_bag.quantity + won;
  end if;
  if carried > 0 then
    insert into public.coder_balls_used (user_id, item_id, quantity) values (caller, ball.item_id, carried)
    on conflict on constraint coder_balls_used_pkey
    do update set quantity = public.coder_balls_used.quantity + carried;
  end if;

  if not gave then
    return jsonb_build_object('outcome', 'hesitated', 'master_balls', won);
  end if;

  egg := public.client_egg(caller, place.client_id, place.is_shiny, ball.item_id);
  update public.coder_workplaces w set gave_egg = true where w.id = place.id;
  return jsonb_build_object(
    'outcome', 'egg',
    'companion_id', egg,
    'species', (select jsonb_build_object('species_id', s.id, 'ko_name', s.ko_name, 'en_name', s.en_name)
                  from public.coder_companions c
                  join public.pokedex_species s on s.id = c.species_id
                 where c.id = egg),
    'master_balls', won);
end;
$$;

revoke execute on function public.give_ball(uuid, text, integer) from public;
grant execute on function public.give_ball(uuid, text, integer) to authenticated;


-- ============================================================
-- work — as before, with how many of each ball were used toward the next Master
-- Ball, and the Master Ball apart from them, as the shop does not sell it:
--
--   "rules": {..., "master_ball_every": 300}
--   "tools": {"milk": {...},
--             "balls": [{"id": "poke-ball", ..., "quantity": 12, "used": 110}, ...],
--             "master_ball": {"id": "master-ball", ..., "quantity": 0, "filled": 262}}
-- ============================================================
create or replace function public.work()
returns jsonb
language plpgsql
stable
security definer
set search_path = ''
as $$
declare
  caller uuid := auth.uid();
  trainer public.coder_trainers;
  g public.coder_settings;
  hours integer;
  unpaid integer;
begin
  if caller is null then
    raise exception 'sign in first' using errcode = '42501';
  end if;
  select * into trainer from public.coder_trainers t where t.user_id = caller;
  if not found then
    return jsonb_build_object('started', false);
  end if;
  select * into g from public.coder_settings;

  hours := public.active_hours(caller, trainer.work_started_at);
  unpaid := greatest(0, hours - trainer.work_hours_paid);

  return jsonb_build_object(
    'started', true,
    'points', public.point_balance(caller),
    'rules', jsonb_build_object(
      'points_per_hour', g.points_per_hour,
      'shift_hours', g.shift_hours,
      'min_work_level', g.min_work_level,
      'bonus_every_hours', g.bonus_every_hours,
      'bonus_points', g.bonus_points,
      'milk_hours', g.milk_hours,
      'master_ball_every', g.master_ball_every),
    'tools', jsonb_build_object(
      'milk', (select jsonb_build_object('id', i.id, 'ko_name', i.ko_name, 'en_name', i.en_name,
                                         'sprite', i.sprite,
                                         'quantity', coalesce(b.quantity, 0))
                 from public.pokedex_items i
                 left join public.coder_bag b on b.user_id = caller and b.item_id = i.id
                where i.id = 'moomoo-milk'),
      'balls', (select jsonb_agg(jsonb_build_object('id', i.id, 'ko_name', i.ko_name, 'en_name', i.en_name,
                                                    'sprite', i.sprite,
                                                    'quantity', coalesce(b.quantity, 0),
                                                    'used', coalesce(u.quantity, 0))
                                 order by l.catch_rate, i.id)
                  from public.coder_balls l
                  join public.pokedex_items i on i.id = l.item_id
                  left join public.coder_bag b on b.user_id = caller and b.item_id = i.id
                  left join public.coder_balls_used u on u.user_id = caller and u.item_id = i.id
                 where l.counts_as > 0),
      'master_ball', (select jsonb_build_object('id', i.id, 'ko_name', i.ko_name, 'en_name', i.en_name,
                                                'sprite', i.sprite,
                                                'quantity', coalesce(b.quantity, 0),
                                                'filled', public.master_ball_filled(caller))
                        from public.pokedex_items i
                        left join public.coder_bag b on b.user_id = caller and b.item_id = i.id
                       where i.id = 'master-ball')),
    'trainer', jsonb_build_object(
      'name', (select p.display_name from public.profiles p where p.id = caller),
      'hours', hours,
      'hours_paid', trainer.work_hours_paid,
      'points_waiting', unpaid * g.points_per_hour
        + (hours / g.bonus_every_hours - trainer.work_hours_paid / g.bonus_every_hours) * g.bonus_points,
      'hours_to_bonus', g.bonus_every_hours - hours % g.bonus_every_hours),
    'workplaces', coalesce((
      select jsonb_agg(jsonb_build_object(
               'id', w.id,
               'slot', w.slot,
               'arrived', up.arrived,
               'hours_to_arrive', case when up.arrived then 0 else g.shift_hours - waited.hours end,
               'client', case when up.arrived then
                   jsonb_build_object('species_id', k.id, 'ko_name', k.ko_name, 'en_name', k.en_name,
                                      'sprites', k.sprites) end,
               'is_shiny', case when up.arrived then w.is_shiny end,
               'shift_hours', case when up.arrived then len.hours end,
               'milk_hours', case when up.arrived then w.milk_hours end,
               'gave_egg', case when up.arrived then w.gave_egg end,
               'task', case when up.arrived then
                   (select jsonb_build_object('id', t.id, 'ko_name', t.ko_name, 'en_name', t.en_name)
                      from public.coder_request_tasks t where t.id = w.task_id) end,
               'types', case when up.arrived then
                   (select jsonb_agg(jsonb_build_object('id', t.id, 'ko_name', t.ko_name, 'en_name', t.en_name)
                                     order by t.id = k.type2)
                      from public.pokedex_types t where t.id in (k.type1, k.type2)) end,
               'can_reroll', up.arrived and w.companion_id is null,
               'worker', case when w.companion_id is not null then jsonb_build_object(
                   'companion_id', w.companion_id,
                   'hours', least(shift.hours, len.hours - w.milk_hours),
                   'aptitude', public.aptitude(c.species_id, k.type1, k.type2),
                   'points', public.shift_pay(c.species_id, c.level, k.type1, k.type2),
                   'can_settle', shift.hours + w.milk_hours >= len.hours) end)
             order by w.slot)
        from public.coder_workplaces w
        join public.pokedex_species k on k.id = w.client_id
        left join public.coder_companions c on c.id = w.companion_id
        cross join lateral (select public.active_hours(caller, w.emptied_at) as hours) waited
        cross join lateral (select public.request_arrived(caller, w.emptied_at) as arrived) up
        cross join lateral (select public.active_hours(caller, w.assigned_at) as hours) shift
        cross join lateral (select public.shift_length(w.is_shiny) as hours) len
       where w.user_id = caller), '[]'::jsonb),
    'pokemon', coalesce((
      select jsonb_agg(jsonb_build_object(
               'id', c.id,
               'species_id', p.id,
               'ko_name', p.ko_name,
               'en_name', p.en_name,
               'sprites', p.sprites,
               'is_shiny', c.is_shiny,
               'gender', c.gender,
               'level', c.level,
               'is_main', c.id = trainer.main_companion_id,
               'types', (select jsonb_agg(jsonb_build_object('id', t.id, 'ko_name', t.ko_name, 'en_name', t.en_name)
                                          order by t.id = p.type2)
                           from public.pokedex_types t where t.id in (p.type1, p.type2)),
               'workplace_id', (select w.id from public.coder_workplaces w where w.companion_id = c.id),
               'ribbons', (select coalesce(jsonb_agg(cr.ribbon_id order by cr.ribbon_id), '[]'::jsonb)
                             from public.coder_companion_ribbons cr where cr.companion_id = c.id),
               'offers', (select jsonb_agg(jsonb_build_object(
                                   'workplace_id', w.id,
                                   'aptitude', public.aptitude(p.id, k.type1, k.type2),
                                   'points', public.shift_pay(p.id, c.level, k.type1, k.type2))
                                 order by w.slot)
                            from public.coder_workplaces w
                            join public.pokedex_species k on k.id = w.client_id
                           where w.user_id = caller and public.request_arrived(caller, w.emptied_at)))
             order by c.level desc, c.hatched_at)
        from public.coder_companions c
        join public.pokedex_species p on p.id = c.species_id
       where c.user_id = caller and c.hatched_at is not null and c.level >= g.min_work_level), '[]'::jsonb));
end;
$$;
