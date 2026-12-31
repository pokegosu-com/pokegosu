'use client'

import Link from 'next/link'
import { useEffect, useState } from 'react'

import { createClient } from '@pokegosu/supabase/client'

import { env } from '@/env'
import { points } from '@/lib/format'
import { eggSpriteUrl, itemSpriteUrl, ko, type Item, type Named } from '@/lib/game'

import { ActionToasts } from '../game/action-toasts'
import { useGame } from '../game/use-game'
import { BuyDialog } from './buy-dialog'

type ShopItem = {
  id: string
  price: number
  /** Held rather than used, so sold once. */
  kept: boolean
  /** Used up on a request: a ball or Moomoo Milk. */
  for_requests: boolean
  item: Item | null
  egg: ({ id: string } & Named) | null
}

const quiet =
  'border-line-strong hover:border-ink rounded-md border px-4 py-1.5 text-sm font-medium disabled:opacity-50'

function useShop() {
  const [items, setItems] = useState<ShopItem[] | null>(null)
  const [failure, setFailure] = useState<string | null>(null)
  useEffect(() => {
    const supabase = createClient()
    supabase
      .from('coder_shop_items')
      .select(
        'id, price, kept, for_requests, item:pokedex_items(id, ko_name, en_name, sprite), egg:coder_egg_kinds(id, ko_name, en_name)',
      )
      .order('position')
      .then(({ data, error }) => {
        if (error) setFailure(error.message)
        else setItems(data as unknown as ShopItem[])
      })
  }, [])
  return { items, failure }
}

/**
 * One thing for sale: its sprite, its name, a line about it, the
 * price and the button. An item's sprite is 30px and drawn at twice that, a
 * whole number of pixels, so it stays crisp; the egg is 96px, like a
 * Pokémon's. `held` is for what is sold once and has been bought.
 */
function Ware({
  sprite,
  large,
  name,
  note,
  price,
  disabled,
  held = false,
  onBuy,
}: {
  sprite: string | undefined
  large: boolean
  name: string
  note: React.ReactNode
  price: number
  disabled: boolean
  held?: boolean
  onBuy: () => void
}) {
  return (
    <li className="border-line flex flex-col items-center gap-2 rounded-lg border p-4 text-center">
      <span className="grid size-24 place-items-center">
        {sprite && (
          // eslint-disable-next-line @next/next/no-img-element -- served by pokedex-web
          <img
            src={sprite}
            alt=""
            className={`[image-rendering:pixelated] ${large ? 'size-24' : 'size-[60px]'}`}
          />
        )}
      </span>
      <span className="text-sm font-medium">{name}</span>
      <span className="text-muted text-xs break-keep">{note}</span>
      <span className="mt-auto font-mono text-sm tabular-nums">{points(price)}</span>
      <button type="button" className={quiet} disabled={disabled || held} onClick={onBuy}>
        {held ? '보유 중' : '구매'}
      </button>
    </li>
  )
}

/**
 * "관동 지방의 포켓몬", from an egg named 관동 알, with "관동 지방" linked to
 * that region's pokedex, which shares the egg's id. Lumiose is a city of
 * Kalos, not a region, so its egg reads "미르시티의 포켓몬".
 */
function RegionNote({ egg }: { egg: { id: string } & Named }) {
  return (
    <>
      <a href={`${env.NEXT_PUBLIC_POKEDEX_URL}/${egg.id}`} className="text-accent hover:text-ink">
        {ko(egg).replace(/ 알$/, '')}
        {egg.id === 'lumiose' ? '시티' : ' 지방'}
      </a>
      의 포켓몬
    </>
  )
}

/**
 * What the Shiny Charm does, as the games put it: the odds themselves are
 * left for the trainer to find out.
 */
const charmNote = '색이 다른 포켓몬을 만나기 쉬워진다'

export function ShopView() {
  const game = useGame()
  const { box, busy, act } = game
  const shop = useShop()
  // What the dialog is asking how many of.
  const [asking, setAsking] = useState<ShopItem | null>(null)
  const failure = game.failure ?? shop.failure

  if (!box || !shop.items) {
    return failure ? (
      <p className="bg-danger-surface text-danger rounded-md px-3 py-2 text-sm">{failure}</p>
    ) : (
      <p className="text-muted text-sm">불러오는 중…</p>
    )
  }
  if (!box.started) {
    return (
      <p className="text-muted text-sm">
        아직 알을 받지 않았습니다.{' '}
        <Link href="/" className="text-accent">
          대시보드에서 시작하세요
        </Link>
      </p>
    )
  }

  const held = (id: string) => box.bag.find((b) => b.id === id)?.quantity ?? 0
  // What is used up on requests comes first: it is what a trainer comes back for.
  const forRequests = shop.items.filter((s) => s.item && s.for_requests)
  const tools = shop.items.filter((s) => s.item && !s.kept && !s.for_requests)
  const kept = shop.items.filter((s) => s.item && s.kept)
  const eggs = shop.items.filter((s) => s.egg)

  return (
    <>
      <div className="flex items-baseline justify-between gap-3">
        <h1 className="text-2xl font-semibold tracking-tight">상점</h1>
        <span className="font-mono text-sm tabular-nums">{points(box.points)}</span>
      </div>
      {failure && (
        <p className="bg-danger-surface text-danger rounded-md px-3 py-2 text-sm">{failure}</p>
      )}
      <ActionToasts
        game={game}
        bought={(id) => {
          const s = shop.items?.find((i) => i.id === id)
          return s?.item ? ko(s.item) : s?.egg ? ko(s.egg) : undefined
        }}
      />

      <section className="space-y-3">
        <h2 className="text-muted text-sm font-medium">도구</h2>
        <ul className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          {forRequests.map((s) => (
            <Ware
              key={s.id}
              sprite={itemSpriteUrl(s.item!)}
              large={false}
              name={ko(s.item!)}
              note={`${held(s.item!.id)}개 보유`}
              price={s.price}
              // Asking changes nothing, so it need not wait on the server, and
              // the button can take the focus back as the dialog closes.
              disabled={box.points < s.price}
              onBuy={() => setAsking(s)}
            />
          ))}
        </ul>
      </section>

      <section className="space-y-3">
        <h2 className="text-muted text-sm font-medium">진화 도구</h2>
        <ul className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          {tools.map((s) => (
            <Ware
              key={s.id}
              sprite={itemSpriteUrl(s.item!)}
              large={false}
              name={ko(s.item!)}
              note={`${held(s.item!.id)}개 보유`}
              price={s.price}
              // Asking changes nothing, so it need not wait on the server, and
              // the button can take the focus back as the dialog closes.
              disabled={box.points < s.price}
              onBuy={() => setAsking(s)}
            />
          ))}
        </ul>
      </section>

      <section className="space-y-3">
        <h2 className="text-muted text-sm font-medium">중요한 물건</h2>
        <ul className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          {kept.map((s) => (
            <Ware
              key={s.id}
              sprite={itemSpriteUrl(s.item!)}
              large={false}
              name={ko(s.item!)}
              note={charmNote}
              price={s.price}
              disabled={busy || box.points < s.price}
              held={held(s.item!.id) > 0}
              onBuy={() => act({ fn: 'buy', shop_item_id: s.id })}
            />
          ))}
        </ul>
      </section>

      <section className="space-y-3">
        <h2 className="text-muted text-sm font-medium">알</h2>
        <ul className="grid grid-cols-2 gap-3 lg:grid-cols-5">
          {eggs.map((s) => (
            <Ware
              key={s.id}
              sprite={eggSpriteUrl}
              large
              name={ko(s.egg!)}
              note={<RegionNote egg={s.egg!} />}
              price={s.price}
              disabled={busy || box.points < s.price}
              onBuy={() => act({ fn: 'buy', shop_item_id: s.id })}
            />
          ))}
        </ul>
      </section>

      {asking?.item && (
        <BuyDialog
          sprite={itemSpriteUrl(asking.item)}
          name={ko(asking.item)}
          held={held(asking.item.id)}
          price={asking.price}
          balance={box.points}
          busy={busy}
          failure={game.failure}
          onBuy={async (quantity) =>
            (await act({ fn: 'buy', shop_item_id: asking.id, quantity })) !== null
          }
          onClose={() => setAsking(null)}
        />
      )}
    </>
  )
}
