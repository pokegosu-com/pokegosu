'use client'

import { useEffect, useRef, useState } from 'react'

import { points } from '@/lib/format'

const step = 'grid place-items-center disabled:opacity-50'

/**
 * How many to buy, asked as the games' shops do: one or ten more or fewer, or
 * the number itself, never past what the points allow, with what it comes to
 * and what it leaves. A sheet from the bottom on a phone, a dialog in the
 * middle of a wide screen.
 */
export function BuyDialog({
  sprite,
  name,
  held,
  price,
  balance,
  busy,
  failure,
  onBuy,
  onClose,
}: {
  sprite: string | undefined
  name: string
  held: number
  price: number
  balance: number
  busy: boolean
  failure: string | null
  /** Answers whether it was bought or refused; false when it could not be asked, which keeps the dialog open. */
  onBuy: (quantity: number) => Promise<boolean>
  onClose: () => void
}) {
  const dialog = useRef<HTMLDialogElement>(null)
  const input = useRef<HTMLInputElement>(null)
  // Empty only while a new number is being typed; it counts as one.
  const [typed, setTyped] = useState<number | null>(1)
  // Whether buying from this dialog failed, as `failure` may be from before it opened.
  const [failed, setFailed] = useState(false)

  const most = Math.max(1, Math.floor(balance / price))
  const clamp = (n: number) => Math.max(1, Math.min(n, most))
  const quantity = clamp(typed ?? 1)

  useEffect(() => {
    const el = dialog.current
    if (!el || el.open) return
    // The dialog itself takes the focus, or a phone would open on its keyboard.
    el.autofocus = true
    el.showModal()
    if (window.matchMedia('(pointer: fine)').matches) {
      input.current?.focus()
      input.current?.select()
    }
  }, [])

  // Closed through the element, so the focus goes back to the button that opened it.
  const close = () => dialog.current?.close()

  return (
    <dialog
      ref={dialog}
      aria-label={`${name} 구매`}
      onClose={onClose}
      // The form covers the dialog, so a press on the dialog itself is on what is behind it.
      onClick={(e) => {
        if (e.target === e.currentTarget) close()
      }}
      className="bg-surface text-ink border-line backdrop:bg-ink/30 lg:max-w-task fixed inset-x-0 top-auto bottom-0 w-full max-w-none rounded-t-2xl border-t outline-none lg:inset-0 lg:m-auto lg:rounded-lg lg:border"
    >
      <form
        onSubmit={async (e) => {
          e.preventDefault()
          if (busy) return
          setFailed(false)
          if (await onBuy(quantity)) close()
          else setFailed(true)
        }}
        className="flex flex-col gap-5 px-4 pt-2.5 pb-[calc(1.25rem+env(safe-area-inset-bottom))] lg:p-6"
      >
        <span className="bg-line-strong mx-auto h-1 w-9 rounded-full lg:hidden" />
        <div className="flex items-center gap-3">
          {sprite && (
            // eslint-disable-next-line @next/next/no-img-element -- served by pokedex-web
            <img src={sprite} alt="" className="size-[60px] [image-rendering:pixelated]" />
          )}
          <div className="flex flex-col gap-1">
            <h2 className="text-base font-semibold">{name}</h2>
            <span className="text-muted text-xs">
              <span className="font-mono tabular-nums">{points(price)}</span> · {held}개 보유
            </span>
          </div>
        </div>
        <div className="border-line-strong has-[input:focus-visible]:outline-accent grid h-[46px] grid-cols-[3.5rem_3rem_minmax(0,1fr)_3rem_3.5rem] rounded-md border has-[input:focus-visible]:outline-2 has-[input:focus-visible]:outline-offset-2">
          <button
            type="button"
            aria-label="10개 줄이기"
            disabled={quantity <= 1}
            onClick={() => setTyped(clamp(quantity - 10))}
            className={`${step} font-mono text-sm`}
          >
            −10
          </button>
          <button
            type="button"
            aria-label="1개 줄이기"
            disabled={quantity <= 1}
            onClick={() => setTyped(clamp(quantity - 1))}
            className={step}
          >
            −
          </button>
          <input
            ref={input}
            type="text"
            inputMode="numeric"
            autoComplete="off"
            aria-label="수량"
            value={typed === null ? '' : quantity}
            onChange={(e) => {
              const digits = e.target.value.replace(/\D/g, '')
              setTyped(digits === '' ? null : clamp(Number(digits)))
            }}
            onBlur={() => setTyped(quantity)}
            className="w-full min-w-0 bg-transparent text-center font-mono text-base tabular-nums outline-none"
          />
          <button
            type="button"
            aria-label="1개 늘리기"
            disabled={quantity >= most}
            onClick={() => setTyped(clamp(quantity + 1))}
            className={step}
          >
            +
          </button>
          <button
            type="button"
            aria-label="10개 늘리기"
            disabled={quantity >= most}
            // From one it goes to ten, so ten at a time stays on round numbers.
            onClick={() => setTyped(clamp(quantity === 1 ? 10 : quantity + 10))}
            className={`${step} font-mono text-sm`}
          >
            +10
          </button>
        </div>
        <dl className="grid grid-cols-[1fr_auto] gap-y-2 text-sm">
          <dt className="text-muted">합계</dt>
          <dd className="text-right font-mono tabular-nums">{points(price * quantity)}</dd>
          <dt className="text-muted">남는 포인트</dt>
          <dd className="text-right font-mono tabular-nums">
            {points(balance - price * quantity)}
          </dd>
        </dl>
        <div className="grid grid-cols-2 gap-2">
          <button
            type="button"
            onClick={close}
            className="border-line-strong hover:border-ink h-11 rounded-md border text-sm font-medium"
          >
            취소
          </button>
          <button
            type="submit"
            disabled={busy || balance < price}
            className="bg-accent text-surface h-11 rounded-md text-sm font-medium disabled:opacity-50"
          >
            구매
          </button>
        </div>
        {failed && failure && (
          <p className="bg-danger-surface text-danger rounded-md px-3 py-2 text-sm">{failure}</p>
        )}
      </form>
    </dialog>
  )
}
