-- ============================================================
-- client_gives_egg — as before, without rounding capture rate × ball ÷ 3 down.
-- Most legendaries have a capture rate of 3, where rounding took the whole of
-- a Great Ball's bonus: it did no better than a Poké Ball, which costs less. A
-- rate that does not divide by 3 gains a little with a Poké Ball too.
-- ============================================================
create or replace function public.client_gives_egg(client_id integer, ball text)
returns boolean
language sql
volatile
set search_path = ''
as $$
  select random() < power(least(255, s.capture_rate * l.catch_rate / 3) / 255.0, 0.75)
    from public.pokedex_species s, public.coder_balls l
   where s.id = client_gives_egg.client_id and l.item_id = client_gives_egg.ball;
$$;
