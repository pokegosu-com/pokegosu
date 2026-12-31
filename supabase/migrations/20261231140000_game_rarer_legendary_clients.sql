-- A request comes from a legendary or mythical Pokémon a fifth as often as
-- from any other. Every species was as likely as the next, and with 94 of 1,025
-- being one, a full board had one or more four times in ten: too often to be a
-- find, and far more than anyone has balls for. Now it is about one time in
-- ten, or some 80 active hours apart at five requests a shift.
--
-- It does not follow the capture rate. That would make the few legendaries at
-- 255 as common as a Pidgey and the 73 at 3 all but gone, though those already
-- take the most balls.
--
-- Requests already up stay as they are.

alter table public.coder_settings
  -- Any other Pokémon is this many times as likely to be a request's client as
  -- a legendary or mythical one.
  add column legendary_client_rarity integer not null default 5 check (legendary_client_rarity >= 1);

alter table public.coder_settings
  alter column legendary_client_rarity drop default;

-- The Pokémon a new workplace is for, drawn from the national pokedex, every
-- species in its default form as likely as the next but for the legendaries
-- and mythicals, so the types common among Pokémon are common among workplaces
-- too. Each draws a wait, legendary_client_rarity times as long for those, and
-- the shortest comes: that is a draw by weight.
create or replace function public.roll_client()
returns integer
language sql
volatile
set search_path = ''
as $$
  select s.id
    from public.pokedex_entries e
    join public.pokedex_species s on s.id = e.species_id
   cross join public.coder_settings g
   where e.dex = 'national' and e.is_default
   order by -ln(1 - random())
            * case when s.category in ('legendary', 'mythical') then g.legendary_client_rarity else 1 end
   limit 1;
$$;
