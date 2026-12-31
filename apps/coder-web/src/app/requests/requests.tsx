'use client'

import Link from 'next/link'
import { useEffect, useState } from 'react'

import { createClient } from '@pokegosu/supabase/client'
import { Command } from '@pokegosu/ui/command'
import { PokeGosuIcon } from '@pokegosu/ui/icon'
import { ProgressBar, TypeChip } from '@pokegosu/ui/pokemon'
import { Toast } from '@pokegosu/ui/toast'

import { env } from '@/env'
import { exactTokens, points } from '@/lib/format'
import { josa } from '@/lib/josa'
import {
  aptitudeLine,
  itemSpriteUrl,
  ko,
  spriteUrl,
  type Ball,
  type BagItem,
  type Named,
  type Sprites,
  type Work,
  type Workplace,
} from '@/lib/game'

import { useWork, type WorkAction, type WorkLast } from '../game/use-work'

type Started = Extract<Work, { started: true }>
type Act = (a: WorkAction) => void

/** How many balls a press hands over, when not one. */
const SEVERAL = 10

/** The ball every request's button hands over, and whether several at a time. */
type Hand = {
  ball: Ball | BagItem
  several: boolean
  onBall: (id: string) => void
  onSeveral: (several: boolean) => void
}

const primary =
  'bg-accent text-surface rounded-md px-3.5 py-2 text-sm font-medium disabled:opacity-50'

/** Hours since the last sync from any machine, or null if none has synced. */
function useHoursSinceSync() {
  const [hours, setHours] = useState<number | null>(null)
  useEffect(() => {
    createClient()
      .from('devices')
      .select('last_sync_at')
      .is('revoked_at', null)
      .not('last_sync_at', 'is', null)
      .order('last_sync_at', { ascending: false })
      .limit(1)
      .then(({ data }) => {
        const at = data?.[0]?.last_sync_at as string | undefined
        if (at) setHours(Math.floor((Date.now() - new Date(at).getTime()) / 3_600_000))
      })
  }, [])
  return hours
}

function say({ action, outcome: o, before }: WorkLast): string | null {
  const started = before?.started ? before : null
  const pokemon = (id: string | undefined) => {
    const found = started?.pokemon.find((p) => p.id === id)
    return found ? ko(found) : '포켓몬'
  }
  switch (`${action.fn}:${o.outcome}`) {
    case 'settle:settled': {
      const place = started?.workplaces.find(
        (w) => 'workplace_id' in action && w.id === action.workplace_id,
      )
      return `${josa(pokemon(place?.worker?.companion_id), '이')} 의뢰를 마치고 ${exactTokens(Number(o.points))} 포인트를 받았다!`
    }
    case 'settle_trainer:settled':
      return `${josa(started?.trainer.name ?? '트레이너', '이')} ${exactTokens(Number(o.points) + Number(o.bonus))} 포인트를 받았다!`
    case 'reroll:rerolled':
      return '의뢰를 거절했다.'
    case 'use_milk:drunk': {
      const place = started?.workplaces.find(
        (w) => 'workplace_id' in action && w.id === action.workplace_id,
      )
      const milk = started ? ko(started.tools.milk) : '튼튼밀크'
      return `${josa(pokemon(place?.worker?.companion_id), '이')} ${josa(milk, '을')} 마시고 힘이 났다!`
    }
    case 'give_ball:egg':
      return `${ko(o.species as Named)}의 알을 받았다!`
    case 'give_ball:hesitated': {
      const place = started?.workplaces.find(
        (w) => 'workplace_id' in action && w.id === action.workplace_id,
      )
      return `${josa(place?.client ? ko(place.client) : '의뢰인', '은')} 아직 망설이고 있다…`
    }
    case 'assign:assigned':
      return `${josa(pokemon(action.fn === 'assign' ? action.companion_id : undefined), '이')} 의뢰를 하러 떠났다.`
    default:
      return null
  }
}

/**
 * The client's gift to a Pokémon of its own line, said apart after the pay.
 * Nothing on the board tells of it beforehand.
 */
function sayGift({ action, outcome: o, before }: WorkLast): string | null {
  const gift = Number(o.family ?? 0)
  if (action.fn !== 'settle' || o.outcome !== 'settled' || gift <= 0) return null
  const started = before?.started ? before : null
  const place = started?.workplaces.find((w) => w.id === action.workplace_id)
  const worker = started?.pokemon.find((p) => p.id === place?.worker?.companion_id)
  const client = josa(place?.client ? ko(place.client) : '의뢰인', '이')
  const to = worker ? ko(worker) : '포켓몬'
  const amount = `${exactTokens(gift)} 포인트`
  // As family: a later stage gives to an earlier one as to a child, an
  // earlier one to a later as to one it looks up to.
  switch (o.line) {
    case 'before':
      return `${client} 대견해하며 ${to}에게 ${amount}를 용돈으로 줬다!`
    case 'after':
      return `${client} 신이 나서 ${to}에게 ${amount}를 더 줬다!`
    default:
      return `${client} ${to}에게 반갑게 인사하며 ${amount}를 더 줬다!`
  }
}

/** The Master Ball that came of the balls just handed over, said apart after what the client did. */
function sayMasterBall({ outcome: o, before }: WorkLast): string | null {
  if (Number(o.master_balls ?? 0) <= 0) return null
  return `${josa(before?.started ? ko(before.tools.master_ball) : '마스터볼', '을')} 받았다!`
}

function Sprite({ src, size }: { src: string | undefined; size: 40 | 56 }) {
  return src ? (
    // eslint-disable-next-line @next/next/no-img-element -- served by pokedex-web
    <img
      src={src}
      alt=""
      width={size}
      height={size}
      className="flex-none [image-rendering:pixelated]"
    />
  ) : (
    <span style={{ width: size, height: size }} className="flex-none" />
  )
}

/** Where a shiny client's sparkles come and go, one after another. */
const TWINKLES = [
  { top: '2%', left: '4%', size: 12, delay: 0 },
  { top: '10%', left: '74%', size: 9, delay: 800 },
  { top: '64%', left: '80%', size: 11, delay: 1600 },
]

/** The client's sprite; a shiny one in its shiny colours, twinkling now and then. */
function ClientSprite({ client, shiny }: { client: { sprites: Sprites }; shiny: boolean }) {
  const src = spriteUrl({ sprites: client.sprites, is_shiny: shiny, gender: null }, 'small')
  if (!shiny) return <Sprite src={src} size={56} />
  return (
    <span className="relative flex-none">
      <Sprite src={src} size={56} />
      {TWINKLES.map((t) => (
        <svg
          key={`${t.top}-${t.left}`}
          viewBox="0 0 16 16"
          aria-hidden
          className="text-sparkle motion-safe:animate-twinkle absolute hidden motion-safe:block"
          style={{
            top: t.top,
            left: t.left,
            width: t.size,
            height: t.size,
            animationDelay: `${t.delay}ms`,
          }}
        >
          <path d="M8 0 9.6 6.4 16 8 9.6 9.6 8 16 6.4 9.6 0 8 6.4 6.4Z" fill="currentColor" />
        </svg>
      ))}
    </span>
  )
}

/** A number in the mono face, beside words in the sans. */
function N({ children }: { children: React.ReactNode }) {
  return <span className="font-mono tabular-nums">{children}</span>
}

/** A request as a notice: who asks, for what, what it pays, and who is on it. */
function Notice({
  dashed,
  shiny = false,
  who,
  title,
  art,
  wanted,
  rewardLabel,
  reward,
  tools,
  status,
  footer,
}: {
  dashed: boolean
  /** From a shiny client: the notice takes the sparkle's gold. */
  shiny?: boolean
  who: React.ReactNode
  title: string
  art: React.ReactNode
  wanted: React.ReactNode
  rewardLabel: string
  reward: number
  /** What can be used up on the request, beside its reward. */
  tools?: React.ReactNode
  status: React.ReactNode
  footer: React.ReactNode
}) {
  return (
    <li
      className={`flex flex-col gap-3.5 rounded-lg border p-5 ${dashed ? 'border-line-strong border-dashed' : 'border-line'} ${shiny ? 'bg-shiny-surface' : ''}`}
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex min-w-0 flex-col gap-1">
          <span className="text-muted text-xs">{who}</span>
          <span className="text-lg font-semibold tracking-tight">{title}</span>
        </div>
        {art}
      </div>
      <p className="flex flex-wrap items-center gap-1 text-[13px]">{wanted}</p>
      {/* As tall as the tools, so the bars below sit level across notices,
          with tools or without. */}
      <div className="flex min-h-11 items-center justify-between gap-2">
        <p className="flex items-baseline gap-2">
          <span className="text-muted text-xs">{rewardLabel}</span>
          <span className="font-mono text-[22px] font-medium tabular-nums">{points(reward)}</span>
        </p>
        {tools}
      </div>
      {status}
      {/* As tall as the picker's button, so the rule sits level across notices
          whatever the footer holds. */}
      <div className="border-line mt-auto flex min-h-[42px] items-center gap-2 border-t pt-3 [box-sizing:content-box]">
        {footer}
      </div>
    </li>
  )
}

/**
 * Hours so far against the whole, with what the bar stands for above it.
 * Hours Moomoo Milk took off come after those worked, fainter, and are
 * counted apart: (3 + 2) / 8.
 */
function Progress({
  left,
  value,
  extra = 0,
  max,
  label,
}: {
  left: React.ReactNode
  value: number
  extra?: number
  max: number
  label: string
}) {
  return (
    <div className="space-y-1.5">
      <p className="text-muted flex justify-between text-xs">
        <span>{left}</span>
        {extra > 0 ? (
          <N>
            <span title={`일한 ${value}시간 + 튼튼밀크 ${extra}시간`}>
              ({value} + {extra}) / {max}
            </span>
          </N>
        ) : (
          <N>
            {value} / {max}
          </N>
        )}
      </p>
      <ProgressBar value={value} extra={extra} max={max} label={label} />
    </div>
  )
}

function Chips({ types }: { types: ({ id: string } & Named)[] }) {
  return (
    <>
      {types.map((t) => (
        <TypeChip key={t.id} id={t.id} name={ko(t)} />
      ))}
    </>
  )
}

/** Gosu's own request, always there: the person codes, and is paid by the hour. */
function GosuNotice({ work, busy, act }: { work: Started; busy: boolean; act: Act }) {
  const { trainer, rules } = work
  return (
    <Notice
      dashed={false}
      who="고수의 의뢰"
      title="코딩"
      art={
        <span className="grid size-14 flex-none place-items-center">
          <PokeGosuIcon size={44} />
        </span>
      }
      wanted={
        <>
          구함 <TypeChip id="normal" name="노말" /> 코딩하는 트레이너
        </>
      }
      rewardLabel="받을 보상"
      reward={trainer.points_waiting}
      status={
        <Progress
          left={
            <>
              보너스 {points(rules.bonus_points)} 까지 <N>{trainer.hours_to_bonus}</N>시간
            </>
          }
          value={rules.bonus_every_hours - trainer.hours_to_bonus}
          max={rules.bonus_every_hours}
          label="보너스까지"
        />
      }
      footer={
        <>
          <span className="min-w-0 flex-1 text-[13px]">
            <span className="block truncate">{trainer.name ?? '트레이너'}</span>
            <span className="text-muted block text-xs">
              코딩한 시간마다 {points(rules.points_per_hour)}
            </span>
          </span>
          {trainer.points_waiting > 0 && (
            <button
              type="button"
              className={primary}
              disabled={busy}
              onClick={() => act({ fn: 'settle_trainer' })}
            >
              받기
            </button>
          )}
        </>
      }
    />
  )
}

/**
 * Who goes: the choice as a button that opens the list, best paid first, and
 * among those paid the same the ones without the Helper Ribbon, so a request
 * goes to a Pokémon still earning one. A Pokémon already out on a request is
 * not offered: it stays until done. Nor is the partner: tokens raise it, so it
 * stays home.
 */
function Picker({
  place,
  work,
  busy,
  act,
  onPick,
}: {
  place: Workplace
  work: Started
  busy: boolean
  act: Act
  onPick: (points: number) => void
}) {
  const candidates = work.pokemon
    .filter((p) => p.workplace_id === null && !p.is_main)
    .map((p) => ({ p, offer: p.offers.find((o) => o.workplace_id === place.id)! }))
    .sort(
      (a, b) =>
        b.offer.points - a.offer.points ||
        Number(a.p.ribbons.includes('helper')) - Number(b.p.ribbons.includes('helper')),
    )
  const [chosen, setChosen] = useState('')
  const [open, setOpen] = useState(false)
  const picked = candidates.find((c) => c.p.id === chosen) ?? candidates[0]
  const offered = picked?.offer.points ?? 0
  useEffect(() => onPick(offered), [offered, onPick])

  if (!picked) {
    return (
      <p className="text-muted text-xs">
        <span
          className="cursor-help underline decoration-dotted underline-offset-2"
          title={[
            '보낼 수 있는 포켓몬',
            `- Lv.${work.rules.min_work_level} 이상`,
            '- 파트너가 아님',
            '- 다른 의뢰를 하고 있지 않음',
          ].join('\n')}
        >
          보낼 수 있는 포켓몬
        </span>
        이 없습니다.
      </p>
    )
  }
  return (
    <div
      className="relative flex w-full items-center gap-2"
      // The list closes when focus leaves it, or on Escape, as a menu does.
      onBlur={(e) => {
        if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false)
      }}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false)
      }}
    >
      <button
        type="button"
        aria-label="보낼 포켓몬"
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="border-line-strong hover:border-ink flex min-w-0 flex-1 items-center gap-2 rounded-md border pr-2 text-left"
      >
        <Sprite src={spriteUrl(picked.p, 'small')} size={40} />
        <span className="min-w-0 flex-1 truncate text-[13px]">
          {ko(picked.p)} <span className="text-muted font-mono text-xs">Lv.{picked.p.level}</span>
        </span>
        <span aria-hidden="true" className="text-muted text-xs">
          ▾
        </span>
      </button>
      <button
        type="button"
        className={primary}
        disabled={busy}
        onClick={() => act({ fn: 'assign', workplace_id: place.id, companion_id: picked.p.id })}
      >
        보내기
      </button>
      {open && (
        <ul
          role="listbox"
          aria-label="보낼 포켓몬"
          className="border-line bg-surface absolute right-0 bottom-full left-0 z-10 mb-2 max-h-72 overflow-y-auto rounded-lg border p-1"
        >
          {candidates.map(({ p, offer }) => (
            <li key={p.id}>
              <button
                type="button"
                role="option"
                aria-selected={p.id === picked.p.id}
                onClick={() => {
                  setChosen(p.id)
                  setOpen(false)
                }}
                className="aria-selected:bg-surface-raised hover:bg-surface-raised flex w-full items-center gap-2 rounded-md pr-2 text-left"
              >
                <Sprite src={spriteUrl(p, 'small')} size={40} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-[13px] font-medium">
                    {p.is_shiny && <span title="색이 다른 포켓몬">✨</span>}
                    {p.ribbons.includes('helper') && <span title="도우미 리본">🎀</span>}
                    {ko(p)} <span className="text-muted font-mono text-xs">Lv.{p.level}</span>
                  </span>
                  <span className="text-muted block text-xs">{aptitudeLine(offer.aptitude)}</span>
                </span>
                <span className="font-mono text-[13px] tabular-nums">{points(offer.points)}</span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

/**
 * The slot of a request turned down, until the next one arrives. It keeps the
 * lines of a notice, its title where theirs are and its bar on the rule where
 * their footers sit, so a row of notices reads level.
 */
function Waiting({ hours, shift }: { hours: number; shift: number }) {
  return (
    <li className="border-line-strong text-muted flex flex-col gap-3.5 rounded-lg border border-dashed p-5">
      <div className="flex min-h-14 flex-col gap-1">
        <span className="text-xs">빈 자리</span>
        <span className="text-ink text-lg font-semibold tracking-tight">새 의뢰를 기다리는 중</span>
      </div>
      <div className="border-line mt-auto flex min-h-[42px] flex-col justify-center border-t pt-3 [box-sizing:content-box]">
        <Progress
          left={
            <>
              <N>{hours}</N>시간 남음
            </>
          }
          value={shift - hours}
          max={shift}
          label="다음 의뢰까지"
        />
      </div>
    </li>
  )
}

/** An item's bag sprite, at its own size. */
function ItemSprite({ item }: { item: BagItem }) {
  const src = itemSpriteUrl(item)
  return src ? (
    // eslint-disable-next-line @next/next/no-img-element -- served by pokedex-web
    <img
      src={src}
      alt=""
      width={30}
      height={30}
      className="flex-none [image-rendering:pixelated]"
    />
  ) : (
    <span className="size-[30px] flex-none" />
  )
}

/** One thing in the bag as a button: its sprite, and how many are left in the corner. */
function ToolIcon({
  item,
  label,
  why,
  busy,
  several = false,
  className = 'rounded-md',
  onClick,
}: {
  item: BagItem
  label: string
  /** Why it cannot be used now, or null when it can. */
  why: string | null
  busy: boolean
  /** Whether a press uses several, marked in the corner across from how many are left. */
  several?: boolean
  className?: string
  onClick: () => void
}) {
  return (
    <button
      type="button"
      aria-label={label}
      title={why ?? label}
      disabled={busy || why !== null}
      onClick={onClick}
      className={`border-line-strong enabled:hover:border-ink relative grid size-11 flex-none place-items-center border disabled:opacity-50 ${className}`}
    >
      <ItemSprite item={item} />
      {several && (
        <span className="border-line-strong bg-surface absolute -top-2 -left-2 rounded-full border px-1 font-mono text-[11px] leading-[15px] tabular-nums">
          ×{SEVERAL}
        </span>
      )}
      <span className="bg-ink text-surface absolute -right-1.5 -bottom-1.5 min-w-[18px] rounded-full px-1 text-center font-mono text-[11px] leading-[18px] tabular-nums">
        {item.quantity}
      </span>
    </button>
  )
}

/**
 * Moomoo Milk and a ball, beside a request's reward, on every request with a
 * client. Milk is for the Pokémon at work, until it is done; a ball for the
 * client, until it has given its egg. The ball is the one picked under ▾, one
 * or several at a time, the same on every request, and what is not usable now
 * is dimmed with why.
 */
function Tools({
  place,
  work,
  hand,
  busy,
  act,
}: {
  place: Extract<Workplace, { arrived: true }>
  work: Started
  hand: Hand
  busy: boolean
  act: Act
}) {
  const [open, setOpen] = useState(false)
  const { milk, balls, master_ball: master } = work.tools
  const { ball } = hand
  // A client gives one egg, and a Master Ball always gets it, so one is enough.
  const quantity = hand.several && ball.id !== master.id ? SEVERAL : 1
  const left = place.worker
    ? place.shift_hours - place.milk_hours - place.worker.hours
    : place.shift_hours
  const milkWhy = !place.worker
    ? '보낸 포켓몬이 없다'
    : place.worker.can_settle
      ? '의뢰를 마쳐서 줄 수 없다'
      : milk.quantity <= 0
        ? `${josa(ko(milk), '이')} 없다`
        : null
  const milkLabel =
    left <= work.rules.milk_hours
      ? `${josa(ko(milk), '을')} 준다 · 남은 시간이 바로 끝난다`
      : `${josa(ko(milk), '을')} 준다 · ${work.rules.milk_hours}시간 빨리 끝난다`
  const ballWhy = place.gave_egg
    ? '이미 알을 받았다'
    : ball.quantity <= 0
      ? `${josa(ko(ball), '이')} 없다`
      : null
  return (
    <span className="flex flex-none gap-2.5">
      <ToolIcon
        item={milk}
        label={milkLabel}
        why={milkWhy}
        busy={busy}
        onClick={() => act({ fn: 'use_milk', workplace_id: place.id })}
      />
      <span
        className="relative flex"
        // The list closes when focus leaves it, or on Escape, as a menu does.
        onBlur={(e) => {
          if (!e.currentTarget.contains(e.relatedTarget)) setOpen(false)
        }}
        onKeyDown={(e) => {
          if (e.key === 'Escape') setOpen(false)
        }}
      >
        <ToolIcon
          item={ball}
          label={`${josa(ko(ball), '을')} ${quantity > 1 ? `${quantity}개까지 ` : ''}건넨다`}
          why={ballWhy}
          busy={busy}
          several={quantity > 1}
          className="rounded-l-md"
          onClick={() =>
            act({ fn: 'give_ball', workplace_id: place.id, item_id: ball.id, quantity })
          }
        />
        <button
          type="button"
          aria-label="건넬 볼"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
          className="border-line-strong text-muted hover:border-ink hover:text-ink h-11 w-[22px] rounded-r-md border border-l-0 text-xs"
        >
          ▾
        </button>
        {open && (
          <div className="border-line bg-surface absolute top-full right-0 z-10 mt-2 w-64 rounded-lg border p-1">
            <ul role="listbox" aria-label="건넬 볼">
              {(master.quantity > 0 ? [master, ...balls] : balls).map((b) => (
                <li key={b.id}>
                  <button
                    type="button"
                    role="option"
                    aria-selected={b.id === ball.id}
                    onClick={() => {
                      hand.onBall(b.id)
                      setOpen(false)
                    }}
                    className="aria-selected:bg-surface-raised hover:bg-surface-raised flex w-full items-center gap-2 rounded-md pr-2 text-left"
                  >
                    <span className="grid size-10 flex-none place-items-center">
                      <ItemSprite item={b} />
                    </span>
                    <span className="min-w-0 flex-1">
                      <span className="block truncate text-[13px] font-medium">{ko(b)}</span>
                      {b.id === master.id && (
                        <span className="text-muted block text-xs">반드시 알을 받는다</span>
                      )}
                    </span>
                    <span className="font-mono text-[13px] tabular-nums">{b.quantity}개</span>
                  </button>
                </li>
              ))}
            </ul>
            <div className="border-line mt-1 flex items-center justify-between border-t p-2">
              <span className="text-muted text-xs">한 번에</span>
              <div
                role="group"
                aria-label="한 번에 건넬 개수"
                className="bg-surface-raised flex gap-0.5 rounded-lg p-0.5"
              >
                {[1, SEVERAL].map((n) => (
                  <button
                    key={n}
                    type="button"
                    aria-pressed={hand.several === n > 1}
                    onClick={() => hand.onSeveral(n > 1)}
                    className="text-muted aria-pressed:bg-surface aria-pressed:text-ink aria-pressed:ring-line rounded-md px-3 py-1 text-[13px] font-medium aria-pressed:ring-1"
                  >
                    {n}개
                  </button>
                ))}
              </div>
            </div>
          </div>
        )}
      </span>
    </span>
  )
}

function RequestNotice({
  place,
  work,
  hand,
  busy,
  act,
}: {
  place: Workplace
  work: Started
  hand: Hand
  busy: boolean
  act: Act
}) {
  const [offered, setOffered] = useState(0)
  if (!place.arrived) {
    return <Waiting hours={place.hours_to_arrive} shift={work.rules.shift_hours} />
  }
  const { client, is_shiny: shiny } = place
  const shift = place.shift_hours
  const worker = place.worker
    ? work.pokemon.find((p) => p.id === place.worker!.companion_id)
    : undefined

  const who = (
    <>
      {shiny && <span title="색이 다른 포켓몬">✨</span>}
      <a
        href={`${env.NEXT_PUBLIC_POKEDEX_URL}/national/${client.species_id}`}
        className="text-muted hover:text-ink"
      >
        {ko(client)}
      </a>
      의 의뢰 · <N>No.{String(client.species_id).padStart(3, '0')}</N>
    </>
  )
  const art = <ClientSprite client={client} shiny={shiny} />
  const tools = <Tools place={place} work={work} hand={hand} busy={busy} act={act} />
  const wanted = (
    <>
      구함 <Chips types={place.types} /> 에 강한 포켓몬
    </>
  )

  if (place.worker && worker) {
    const done = place.worker.can_settle
    return (
      <Notice
        dashed={false}
        shiny={shiny}
        who={who}
        title={ko(place.task)}
        art={art}
        wanted={wanted}
        rewardLabel="보상"
        reward={place.worker.points}
        tools={tools}
        status={
          <Progress
            left={
              done ? (
                '의뢰를 마쳤다!'
              ) : (
                <>
                  <N>{shift - place.milk_hours - place.worker.hours}</N>시간 남음
                </>
              )
            }
            value={place.worker.hours}
            extra={place.milk_hours}
            max={shift}
            label="의뢰를 마칠 때까지"
          />
        }
        footer={
          <>
            <Sprite src={spriteUrl(worker, 'small')} size={40} />
            <Link href={`/box/${worker.id}`} className="group min-w-0 flex-1 text-[13px]">
              <span className="group-hover:text-accent block truncate">
                {worker.is_shiny && <span title="색이 다른 포켓몬">✨</span>}
                {ko(worker)} <span className="text-muted font-mono text-xs">Lv.{worker.level}</span>
              </span>
              <span className="text-muted block text-xs">
                {aptitudeLine(place.worker.aptitude)}
              </span>
            </Link>
            {done ? (
              <button
                type="button"
                className={primary}
                disabled={busy}
                onClick={() => act({ fn: 'settle', workplace_id: place.id })}
              >
                보상 받기
              </button>
            ) : (
              <span className="text-muted text-xs">일하는 중</span>
            )}
          </>
        }
      />
    )
  }

  return (
    <Notice
      dashed
      shiny={shiny}
      who={who}
      title={ko(place.task)}
      art={art}
      wanted={wanted}
      rewardLabel="보상"
      reward={offered}
      tools={tools}
      status={
        <p className="text-muted text-xs">
          도와줄 포켓몬을 기다리고 있다 ·{' '}
          {shiny && (
            <>
              <N>{shift}</N>시간이면 끝난다 ·{' '}
            </>
          )}
          <button
            type="button"
            className="text-accent hover:text-ink"
            disabled={busy}
            onClick={() => act({ fn: 'reroll', workplace_id: place.id })}
          >
            거절하기
          </button>
        </p>
      }
      footer={<Picker place={place} work={work} busy={busy} act={act} onPick={setOffered} />}
    />
  )
}

/**
 * How far the next Master Ball is. Pointed at, or pressed where nothing points,
 * it says which balls were handed over toward it.
 */
function MasterBall({ work }: { work: Started }) {
  const [open, setOpen] = useState(false)
  const { balls, master_ball: master } = work.tools
  const every = work.rules.master_ball_every
  return (
    <div
      className="group relative order-3 w-full lg:order-2 lg:-my-3 lg:ml-auto lg:w-auto lg:self-center"
      onBlur={() => setOpen(false)}
      onKeyDown={(e) => {
        if (e.key === 'Escape') setOpen(false)
      }}
    >
      <button
        type="button"
        aria-label={`${ko(master)}까지 ${master.filled} / ${every}, 사용한 볼`}
        aria-expanded={open}
        onClick={() => setOpen(!open)}
        className="flex h-11 w-full items-center gap-2 text-xs"
      >
        <ItemSprite item={master} />
        <span className="text-muted">{ko(master)}까지</span>
        <span className="flex-1 lg:w-32 lg:flex-none">
          <ProgressBar value={master.filled} max={every} label={`${ko(master)}까지`} />
        </span>
        <N>
          {master.filled} / {every}
        </N>
      </button>
      <div
        className={`border-line bg-surface absolute top-full left-0 z-20 w-54 rounded-lg border py-2 pr-3 pl-1 ${open ? '' : 'hidden group-hover:block'}`}
      >
        <p className="text-muted py-0.5 pl-2 text-xs">사용한 볼</p>
        <ul>
          {balls.map((b) => (
            <li key={b.id} className="flex items-center gap-2 text-[13px]">
              <span className="grid h-9 w-10 flex-none place-items-center">
                <ItemSprite item={b} />
              </span>
              <span className="flex-1 font-medium">{ko(b)}</span>
              <span className="font-mono tabular-nums">{b.used}개</span>
            </li>
          ))}
        </ul>
      </div>
    </div>
  )
}

export function RequestsView() {
  const { work, failure, busy, last, act } = useWork()
  const sinceSync = useHoursSinceSync()
  const [ballId, setBallId] = useState<string | null>(null)
  const [masterPicked, setMasterPicked] = useState(false)
  const [several, setSeveral] = useState(true)
  const message = last ? say(last) : null
  const gift = last ? sayGift(last) : null
  const masterBall = last ? sayMasterBall(last) : null

  if (!work) {
    return failure ? (
      <p className="bg-danger-surface text-danger rounded-md px-3 py-2 text-sm">{failure}</p>
    ) : (
      <p className="text-muted text-sm">불러오는 중…</p>
    )
  }
  if (!work.started) {
    return (
      <p className="text-muted text-sm">
        아직 알을 받지 않았습니다.{' '}
        <Link href="/" className="text-accent">
          대시보드에서 시작하세요
        </Link>
      </p>
    )
  }

  const { balls, master_ball: master } = work.tools
  // The ball picked, or else the commonest one there is any of. A Master Ball is
  // picked for one client: after it the button goes back to the ball before, or
  // the next one to come would be handed over by a press meant for a Poké Ball.
  const ball =
    masterPicked && master.quantity > 0
      ? master
      : (balls.find((b) => b.id === ballId) ?? balls.find((b) => b.quantity > 0) ?? balls[0])
  const hand: Hand = {
    ball,
    several,
    onBall: (id) => {
      setMasterPicked(id === master.id)
      if (id !== master.id) setBallId(id)
    },
    onSeveral: setSeveral,
  }
  const actOnRequest: Act = (action) => {
    if (action.fn === 'give_ball') setMasterPicked(false)
    act(action)
  }
  const out = work.workplaces.filter((w) => w.worker).length
  const ready = work.workplaces.filter((w) => w.worker?.can_settle).length

  return (
    <>
      <div className="flex flex-wrap items-baseline gap-x-6 gap-y-3">
        <div className="flex items-baseline gap-3">
          <h1 className="text-2xl font-semibold tracking-tight">의뢰</h1>
          <span className="text-muted text-xs">
            진행 중{' '}
            <N>
              {out} / {work.workplaces.length}
            </N>
            {ready > 0 && (
              <>
                {' · 끝난 의뢰 '}
                <N>{ready}</N>
              </>
            )}
          </span>
        </div>
        <MasterBall work={work} />
        <span className="order-2 ml-auto font-mono text-sm tabular-nums lg:order-3 lg:ml-0">
          {points(work.points)}
        </span>
      </div>
      {failure && (
        <p className="bg-danger-surface text-danger rounded-md px-3 py-2 text-sm">{failure}</p>
      )}
      <Toast id={last}>{message}</Toast>
      <Toast id={gift ? last : null}>{gift}</Toast>
      <Toast id={masterBall ? last : null}>{masterBall}</Toast>

      <ul className="grid gap-3 lg:grid-cols-3">
        <GosuNotice work={work} busy={busy} act={act} />
        {work.workplaces.map((place) => (
          <RequestNotice
            key={place.id}
            place={place}
            work={work}
            hand={hand}
            busy={busy}
            act={actOnRequest}
          />
        ))}
      </ul>

      {sinceSync !== null && sinceSync >= 2 && (
        <div className="text-muted max-w-2xl space-y-2 text-xs">
          <p>
            마지막 동기화가 <N>{sinceSync}</N>시간 전입니다. 그동안 코딩했는데 시간이 늘지 않았다면
            그 기기에서 이것을 실행해 보세요.
          </p>
          <Command command="pokegosu coder hook doctor" />
        </div>
      )}
    </>
  )
}
