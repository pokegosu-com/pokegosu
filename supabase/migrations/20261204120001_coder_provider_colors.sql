-- ============================================================
-- providers — every coding agent carries its own colour.
--
-- Charts used to hand colours out by rank: Claude Code had its own, and the
-- others took the next free one in order of tokens, so Codex and Antigravity
-- could swap colours from one range to the next. A colour is now part of the
-- agent, and an agent cannot be added without one.
--
-- Each has a light and a dark value, as every colour in DESIGN.md does,
-- written as oklch() like theme.css. The check keeps a value something CSS
-- can draw; an empty one would pass not null and leave the agent invisible.
--
-- A colour comes from the agent's own logo, so a reader knows it at a
-- glance, then moves in lightness until it holds 3:1 on the page in its theme
-- and stays apart from every other agent's to a reader with any of the three
-- common colour blindnesses. A new agent's has to pass the same, against all
-- of these.
--
-- usage() hands them out with each agent. Everything else in it is as in
-- 20260927120008_coder_usage_deleted_devices.
-- ============================================================
alter table public.providers
  add column light_color text,
  add column dark_color  text;

-- Claude Code's logo is one clay orange, which holds 3:1 on both grounds.
update public.providers set light_color = 'oklch(0.67 0.13 39)', dark_color = 'oklch(0.67 0.13 39)'
 where id = 'claude_code';
-- Codex's runs from indigo to lavender: the deep end on the light page, the
-- pale end on the dark one.
update public.providers set light_color = 'oklch(0.44 0.2 282)', dark_color = 'oklch(0.77 0.12 288)'
 where id = 'codex';
-- Antigravity's is Google's four colours over a blue. Its green is Claude
-- Code's orange to a red-blind reader, so it takes the blue, kept apart from
-- Codex's indigo by lightness.
update public.providers set light_color = 'oklch(0.64 0.19 260)', dark_color = 'oklch(0.52 0.17 258)'
 where id = 'antigravity';

alter table public.providers
  alter column light_color set not null,
  alter column dark_color  set not null,
  add constraint light_color_is_oklch check (light_color ~ '^oklch\([0-9. ]+\)$'),
  add constraint dark_color_is_oklch  check (dark_color ~ '^oklch\([0-9. ]+\)$');


create or replace function public.usage(range_start timestamptz, range_end timestamptz)
returns jsonb
language plpgsql
stable
set search_path = ''
as $$
begin
  -- 22023 is invalid_parameter_value, which PostgREST answers with a 400.
  if range_start <> date_trunc('hour', range_start, 'UTC')
     or range_end <> date_trunc('hour', range_end, 'UTC') then
    raise exception 'range_start and range_end must be on the hour in UTC' using errcode = '22023';
  end if;
  if range_end <= range_start then
    raise exception 'range_end must be after range_start' using errcode = '22023';
  end if;
  if range_end - range_start > interval '31 days' then
    raise exception 'the range is longer than 31 days' using errcode = '22023';
  end if;

  return (
    with ledger as (
      select r.device_id, r.provider, r.hour_bucket, r.tokens::bigint as tokens
        from public.usage_rollups r
       where r.hour_bucket >= range_start and r.hour_bucket < range_end
    ),
    by_provider as (
      select l.provider, p.display_name, p.light_color, p.dark_color, sum(l.tokens) as tokens
        from ledger l
        join public.providers p on p.id = l.provider
       group by l.provider, p.display_name, p.light_color, p.dark_color
    ),
    by_device as (
      select l.device_id, case when d.revoked_at is null then d.name end as name,
             sum(l.tokens) as tokens,
             (select jsonb_object_agg(s.provider, s.tokens)
                from (select l2.provider, sum(l2.tokens) as tokens
                        from ledger l2 where l2.device_id = l.device_id
                       group by l2.provider) s) as providers
        from ledger l
        left join public.devices d on d.id = l.device_id
       group by l.device_id, d.name, d.revoked_at
    ),
    by_hour as (
      select l.hour_bucket, sum(l.tokens) as tokens,
             (select jsonb_object_agg(s.provider, s.tokens)
                from (select l2.provider, sum(l2.tokens) as tokens
                        from ledger l2 where l2.hour_bucket = l.hour_bucket
                       group by l2.provider) s) as providers
        from ledger l
       group by l.hour_bucket
    )
    select jsonb_build_object(
      'from', to_char(range_start at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
      'to', to_char(range_end at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
      'total', coalesce((select sum(l.tokens) from ledger l), 0)::text,
      'providers', coalesce((
        select jsonb_agg(
                 jsonb_build_object('provider', b.provider, 'display_name', b.display_name,
                                    'light_color', b.light_color, 'dark_color', b.dark_color,
                                    'tokens', b.tokens)
                 order by b.tokens desc, b.provider)
          from by_provider b), '[]'::jsonb),
      'devices', coalesce((
        select jsonb_agg(
                 jsonb_build_object('device_id', b.device_id, 'device_name', b.name, 'tokens', b.tokens,
                                    'providers', b.providers)
                 order by b.tokens desc, b.device_id::text)
          from by_device b), '[]'::jsonb),
      'hours', coalesce((
        select jsonb_agg(
                 jsonb_build_object(
                   'hour_bucket', to_char(h.hour_bucket at time zone 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'),
                   'tokens', h.tokens,
                   'providers', h.providers)
                 order by h.hour_bucket)
          from by_hour h), '[]'::jsonb))
  );
end;
$$;
