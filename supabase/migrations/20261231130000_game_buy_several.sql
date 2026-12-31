-- ============================================================
-- buy — as before, and an item can be bought several at a time, for one entry
-- in the points. An egg is drawn and a kept item sold once, so those are only
-- ever bought singly. A quantity below one is refused before the price is
-- worked out: a negative one would pay the person.
--
--   {"shop_item_id": "poke-ball", "quantity": 30}
--
--   → {"outcome": "bought", "points": 27300}
--   → {"outcome": "bad_quantity"}
-- ============================================================
drop function public.buy(text);
create function public.buy(shop_item_id text, quantity integer default 1)
returns jsonb
language plpgsql
volatile
security definer
set search_path = ''
as $$
declare
  caller uuid := auth.uid();
  trainer public.coder_trainers := public.lock_trainer(caller);
  wanted public.coder_shop_items;
  balance bigint;
  total bigint;
  egg uuid;
begin
  if trainer.user_id is null then
    return jsonb_build_object('outcome', 'not_started');
  end if;
  select * into wanted from public.coder_shop_items s where s.id = buy.shop_item_id;
  if wanted.id is null then
    return jsonb_build_object('outcome', 'not_found');
  end if;
  if buy.quantity is null or buy.quantity < 1
     or (buy.quantity > 1 and (wanted.item_id is null or wanted.kept)) then
    return jsonb_build_object('outcome', 'bad_quantity');
  end if;
  if wanted.kept and exists (select 1 from public.coder_bag b
                              where b.user_id = caller and b.item_id = wanted.item_id and b.quantity > 0) then
    return jsonb_build_object('outcome', 'already_held');
  end if;
  balance := public.point_balance(caller);
  total := wanted.price::bigint * buy.quantity;
  if balance < total then
    return jsonb_build_object('outcome', 'not_enough_points');
  end if;

  insert into public.coder_point_entries (user_id, points, reason) values (caller, -total, 'purchase');
  if wanted.item_id is not null then
    insert into public.coder_bag (user_id, item_id, quantity) values (caller, wanted.item_id, buy.quantity)
    on conflict (user_id, item_id) do update set quantity = public.coder_bag.quantity + buy.quantity;
    return jsonb_build_object('outcome', 'bought', 'points', balance - total);
  end if;

  egg := public.roll_egg(caller, wanted.egg_kind);
  return jsonb_build_object('outcome', 'bought', 'points', balance - total, 'companion_id', egg);
end;
$$;

revoke execute on function public.buy(text, integer) from public;
grant execute on function public.buy(text, integer) to authenticated;
