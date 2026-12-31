import Link from 'next/link'
import { notFound } from 'next/navigation'

import { ProgressBar, TypeChip } from '@pokegosu/ui/pokemon'

import { dexKinds, dexNo, every, ko, type Named, once, pokedex, typeNames } from '@/lib/pokedex'

import { Family, type Stage } from './family'
import { FormMarks, FormSprite } from './marks'
import { ShinyChoice } from './shiny'
import { LookLink, Shown } from './shown'
import { Sprite } from './sprite'

type Method = {
  trigger: Named & { id: string }
  level: number | null
  item: Named | null
  held_item: Named | null
  min_happiness: number | null
  time_of_day: string | null
  relative_physical_stats: number | null
  min_beauty: number | null
  chance: number | null
  gender: string | null
  known_move: Named | null
  location: Named | null
  party: Named | null
  trade_species: Named | null
  party_type: Named | null
  known_move_type: Named | null
  min_affection: number | null
  needs_overworld_rain: boolean
  turn_upside_down: boolean
  region: Named | null
  version: Named | null
  natures: string[] | null
  min_damage_taken: number | null
  used_move: Named | null
  min_move_count: number | null
  min_steps: number | null
  needs_multiplayer: boolean
}

const PHYSICAL_STATS: Record<number, string> = {
  1: '공격 > 방어',
  0: '공격 = 방어',
  [-1]: '공격 < 방어',
}

const TIMES_OF_DAY: Record<string, string> = {
  day: '낮',
  night: '밤',
  dusk: '저녁',
  'full-moon': '보름달 밤',
}

/** A name with 와 or 과, as its last syllable ends in a vowel or not. */
function withAnd(name: string): string {
  const last = name.charCodeAt(name.length - 1) - 0xac00
  const closed = last >= 0 && last < 11172 && last % 28 !== 0
  return `${name}${closed ? '과' : '와'}`
}

/**
 * What an evolution takes, as a phrase: "Lv.16", "천둥의돌 사용", "친밀도 · 밤",
 * "금속코트 지닌 채 통신교환", "Lv.7 · 성격값 50%", "Lv.20 · ♀",
 * "구르기 배운 채 레벨업", "천관산에서 레벨업", "레벨업 · 동료 총어",
 * "쪼마리와 통신교환", "딱정곤과 통신교환", "Lv.32 · 동료 악타입",
 * "페어리타입 기술 배운 채 레벨업 · 절친도", "Lv.50 · 비", "Lv.30 · 기기를 거꾸로",
 * "Lv.25 · 저녁", "천둥의돌 사용 · 알로라에서", "Lv.53 · 썬에서", "Lv.30 · 성격 13가지",
 * "딸기사탕공예 지닌 채 빙글빙글 돌기 · 낮", "모래먼지구덩이에서 고인돌 아래 지나기 · 데미지 49 이상",
 * "배리어러시 20번 속공으로 쓰기", "반동 데미지 받기 · ♂ · 데미지 294 이상",
 * "피트블록 사용 · 보름달 밤", "배틀 중 Lv.25 · 성격값 1%", "함께 1000걸음",
 * "Lv.38 · 유니온서클", "분노의주먹 20번 쓰기".
 */
function takes(method: Method): string {
  const parts: string[] = []
  if (method.item) parts.push(`${ko(method.item)} 사용`)
  else if (method.held_item) parts.push(`${ko(method.held_item)} 지닌 채 ${ko(method.trigger)}`)
  else if (method.trigger.id === 'level-up' && method.level) parts.push(`Lv.${method.level}`)
  else if (method.trigger.id === 'in-battle-level-up' && method.level)
    parts.push(`배틀 중 Lv.${method.level}`)
  else if (method.known_move) parts.push(`${ko(method.known_move)} 배운 채 ${ko(method.trigger)}`)
  else if (method.known_move_type)
    parts.push(`${ko(method.known_move_type)}타입 기술 배운 채 ${ko(method.trigger)}`)
  else if (method.location) parts.push(`${ko(method.location)}에서 ${ko(method.trigger)}`)
  else if (method.party) parts.push(`${ko(method.trigger)} · 동료 ${ko(method.party)}`)
  else if (method.trade_species)
    parts.push(`${withAnd(ko(method.trade_species))} ${ko(method.trigger)}`)
  else if (method.used_move)
    parts.push(`${ko(method.used_move)} ${method.min_move_count}번 ${ko(method.trigger)}`)
  // A way that is not a level-up says what it is first, as recoil damage
  // does, even with nothing to lead it.
  else if (method.trigger.id !== 'level-up') parts.push(ko(method.trigger))
  // Without the number: the games ask 220 up to Generation VII and 160 since,
  // the same for every species in a game, and PokéAPI mixes the two.
  if (method.min_happiness) parts.push('친밀도')
  // Pokémon-Amie's hearts, which the games count apart from friendship.
  if (method.min_affection) parts.push('절친도')
  if (method.party_type) parts.push(`동료 ${ko(method.party_type)}타입`)
  if (method.needs_overworld_rain) parts.push('비')
  if (method.turn_upside_down) parts.push('기기를 거꾸로')
  if (method.time_of_day) parts.push(TIMES_OF_DAY[method.time_of_day])
  if (method.relative_physical_stats !== null)
    parts.push(PHYSICAL_STATS[method.relative_physical_stats])
  if (method.min_beauty) parts.push('아름다움')
  // Which half is fixed for each Pokémon, by its personality value.
  if (method.chance) parts.push(`성격값 ${method.chance}%`)
  if (method.gender) parts.push(method.gender === 'female' ? '♀' : '♂')
  if (method.region) parts.push(`${ko(method.region)}에서`)
  if (method.version) parts.push(`${ko(method.version)}에서`)
  // Which of the 25 natures, too many to name: the form it ends in says
  // which half they are.
  if (method.natures) parts.push(`성격 ${method.natures.length}가지`)
  if (method.min_damage_taken) parts.push(`데미지 ${method.min_damage_taken} 이상`)
  // Walked together in Let's Go, and with other players in a Union Circle.
  if (method.min_steps) parts.push(`함께 ${method.min_steps}걸음`)
  if (method.needs_multiplayer) parts.push('유니온서클')
  return parts.join(' · ') || ko(method.trigger)
}

/** What takes() reads of an evolution method, each name it says by its own. */
const METHOD = `level, min_happiness, time_of_day, relative_physical_stats, min_beauty, chance, gender,
  min_affection, needs_overworld_rain, turn_upside_down, natures, min_damage_taken,
  min_move_count, min_steps, needs_multiplayer, used_move:pokedex_moves!used_move(ko_name, en_name),
  trigger:pokedex_evolution_triggers(id, ko_name, en_name),
  item:pokedex_items!item(ko_name, en_name),
  held_item:pokedex_items!held_item(ko_name, en_name),
  known_move:pokedex_moves!known_move(ko_name, en_name),
  location:pokedex_locations(ko_name, en_name),
  party:pokedex_species!party_species_id(ko_name, en_name),
  trade_species:pokedex_species!trade_species_id(ko_name, en_name),
  party_type:pokedex_types!party_type(ko_name, en_name),
  known_move_type:pokedex_types!known_move_type(ko_name, en_name),
  region:pokedex_regions(ko_name, en_name),
  version:pokedex_versions(ko_name, en_name)`

function genderRatio(rate: number): string {
  if (rate < 0) return '성별 없음'
  const female = (rate / 8) * 100
  return `♂ ${100 - female}% · ♀ ${female}%`
}

const CATEGORIES: Record<string, string> = { baby: '아기', legendary: '전설', mythical: '환상' }

const STATS = [
  ['hp', 'HP'],
  ['attack', '공격'],
  ['defense', '방어'],
  ['special_attack', '특수공격'],
  ['special_defense', '특수방어'],
  ['speed', '스피드'],
] as const

/**
 * Looks listed in their own order rather than the default first: Zygarde's
 * read as it grows, 10% to 50% to Complete, though 50% stays the default.
 */
const LOOK_ORDER = ['zygarde-10', 'zygarde-50', 'zygarde-complete']

/** Where a look goes among the others; any not in LOOK_ORDER keeps its place. */
function lookRank(slug: string): number {
  return LOOK_ORDER.indexOf(slug)
}

/** A form's own name, or 기본 for a default form the games name nothing. */
function formName(form: { ko_form_name: string | null; en_form_name: string | null }): string {
  return form.ko_form_name ?? form.en_form_name ?? '기본'
}

/**
 * Every entry of a pokedex, with this pokedex's text on each: each pokedex
 * writes its own. A build renders every page of a pokedex from these rows,
 * read once, rather than asking the database again on each page.
 */
function dexEntries(dex: string) {
  return once(`entries:${dex}`, () =>
    every((from, to) =>
      pokedex()
        .from('pokedex_entries')
        .select('number, is_default, ko_description, en_description, species:pokedex_species(*)')
        .eq('dex', dex)
        .order('species_id')
        .range(from, to),
    ),
  )
}

/**
 * What a family tree shows of each species: its names rather than every
 * item, move and place. Read once for every pokedex.
 */
function familyMembers() {
  return once('members', () =>
    every((from, to) =>
      pokedex()
        .from('pokedex_species')
        .select(
          `id, slug, ko_name, en_name, ko_form_name, en_form_name, form_of, evolves_from_id,
          front:sprites->>front, front_shiny:sprites->>front_shiny,
          method:pokedex_evolution_methods!evolution_method(${METHOD}),
          latest:pokedex_latest_evolutions(method:pokedex_evolution_methods(${METHOD}))`,
        )
        .order('id')
        .range(from, to),
    ),
  )
}

/**
 * Every number every pokedex lists, each built as a file. Each comes with its
 * pokedex: as in Next.js, params reach a page only from a layout above it,
 * never from the [dex] page beside it.
 */
export async function generateStaticParams() {
  const rows = await every((from, to) =>
    pokedex()
      .from('pokedex_entries')
      .select('dex, number')
      .eq('is_default', true)
      .order('dex')
      .order('number')
      .range(from, to),
  )
  return rows.map(({ dex, number }) => ({ dex, number: String(number) }))
}

export default async function Entry({ params }: PageProps<'/[dex]/[number]'>) {
  const { dex, number } = await params
  const n = Number(number)
  if (!Number.isInteger(n) || n < 0) notFound()

  const [chain, allMembers, kinds, types] = await Promise.all([
    dexEntries(dex),
    familyMembers(),
    dexKinds(),
    typeNames(),
  ])
  const kind = kinds.find((k) => k.id === dex)
  if (!kind) notFound()
  const dexName = ko(kind)
  // The default form first.
  const forms = {
    data: chain
      .filter((e) => e.number === n)
      .sort((a, b) => Number(b.is_default) - Number(a.is_default) || a.species.id - b.species.id),
  }
  if (!forms.data.length) notFound()
  // The numbers either side, in the same pokedex.
  const around = {
    data: chain
      .filter((e) => e.is_default && (e.number === n - 1 || e.number === n + 1))
      .sort((a, b) => a.number - b.number),
  }

  // Every form in this pokedex, only as much as finds a family: follow
  // evolves_from_id, and link each by its number here. A stage this pokedex
  // does not list is left out: Kanto's has no Pichu.
  const entries = new Map(
    chain.map(({ number, is_default, species: s }) => [s.id, { number, is_default }]),
  )
  const parents = new Map(chain.map(({ species: s }) => [s.id, s.evolves_from_id]))
  const firstOf = (id: number): number => {
    const parent = parents.get(id)
    return parent ? firstOf(parent) : id
  }
  const stageOf = (id: number): number => {
    const parent = parents.get(id)
    return parent ? stageOf(parent) + 1 : 0
  }
  const firsts = new Set(forms.data.map(({ species: p }) => firstOf(p.id)))
  const familyIds = new Set([...parents.keys()].filter((id) => firsts.has(firstOf(id))))
  const members = { data: allMembers.filter((f) => familyIds.has(f.id)) }
  // By stage before number: a baby came in a later generation, so Pichu's
  // number is higher than Raichu's, yet it comes first.
  const everyMember = members.data
    .map((f) => ({ ...f, ...entries.get(f.id)! }))
    .sort((a, b) => stageOf(a.id) - stageOf(b.id) || a.number - b.number)
  const familyOf = (id: number) => everyMember.filter((f) => firstOf(f.id) === firstOf(id))

  // A form its own species becomes, as Charizard Mega Evolves: a stage in the
  // family, not a look of the species. It may come from another of the
  // species' forms, as Mega Floette comes from Floette of the Eternal Flower.
  const speciesOf = new Map(
    [...forms.data.map(({ species: f }) => f), ...members.data].map((f) => [
      f.id,
      f.form_of ?? f.id,
    ]),
  )
  const isStage = (form: { form_of: number | null; evolves_from_id: number | null }) =>
    form.form_of !== null &&
    form.evolves_from_id !== null &&
    speciesOf.get(form.evolves_from_id) === form.form_of

  // The national pokedex shows the main line's newest games' way, a Thunder
  // Stone for Magnezone; a regional one, the oldest's, Mt. Coronet.
  const methodOf = (f: (typeof everyMember)[number]) =>
    (dex === 'national' ? f.latest?.method : null) ?? f.method

  // A form's page links by its number, by its name unless it is the default,
  // and with ?gender=female for a female that looks different.
  const hrefOf = (number: number, f: { is_default: boolean; slug: string }, female = false) => {
    const query = new URLSearchParams()
    if (!f.is_default) query.set('form', f.slug)
    if (female) query.set('gender', 'female')
    return query.size ? `/${dex}/${number}?${query}` : `/${dex}/${number}`
  }

  // A form's family as a tree, cut to the way down to it and all that comes
  // after: on Vaporeon's page, Eevee's other evolutions are not Vaporeon's to
  // show. A first stage evolves from none this pokedex lists.
  const stagesOf = (id: number): Stage[] => {
    const family = familyOf(id)
    const listed = new Set(family.map((f) => f.id))
    const from = (parent: number | null): Stage[] =>
      family
        .filter((f) =>
          parent === null
            ? f.evolves_from_id === null || !listed.has(f.evolves_from_id)
            : f.evolves_from_id === parent,
        )
        .map((f) => ({
          id: f.id,
          href: hrefOf(f.number, f),
          name: isStage(f) ? formName(f) : ko(f),
          // Raichu and Alolan Raichu are both Pichu's family.
          form: f.form_of !== null && !isStage(f) ? formName(f) : null,
          number: f.number,
          front: f.front ?? undefined,
          shiny: f.front_shiny ?? undefined,
          method: parent !== null && methodOf(f) ? takes(methodOf(f)!) : null,
          next: from(f.id),
        }))
    const holds = (s: Stage): boolean => s.id === id || s.next.some(holds)
    const cut = (stages: Stage[]): Stage[] =>
      stages.filter(holds).map((s) => (s.id === id ? s : { ...s, next: cut(s.next) }))
    return cut(from(null))
  }

  // Every form, and where a female looks different, as Pikachu's tail does,
  // the male and the female each. Each links to itself. A stage is in the
  // family instead.
  const lookForms = forms.data
    .filter(({ species: f }) => !isStage(f))
    .sort((a, b) => lookRank(a.species.slug) - lookRank(b.species.slug))
  const manyForms = lookForms.length > 1
  const looks = lookForms.flatMap(({ is_default, species: f }) => {
    const s = f.sprites as {
      front?: string
      front_female?: string
      front_shiny?: string
      front_shiny_female?: string
    }
    const look = (key: string, src: string | undefined, label: string, isFemale: boolean) => ({
      key,
      src,
      shiny: isFemale ? s.front_shiny_female : s.front_shiny,
      label,
      href: hrefOf(n, { is_default, slug: f.slug }, isFemale),
      id: f.id,
      female: isFemale,
    })
    const name = manyForms ? `${formName(f)} ` : ''
    return s.front_female
      ? [
          look(`${f.id}-male`, s.front, `${name}수컷의 모습`, false),
          look(`${f.id}-female`, s.front_female, `${name}암컷의 모습`, true),
        ]
      : [look(`${f.id}`, s.front, formName(f), false)]
  })
  const previous = around.data!.find((e) => e.number === n - 1)
  const next = around.data!.find((e) => e.number === n + 1)
  const slugs = forms.data.map(({ species: f }) => f.slug)

  return (
    <main className="max-w-wide mx-auto flex w-full flex-1 flex-col gap-8 px-4 lg:px-6 py-8">
      <nav className="text-muted flex justify-between gap-4 text-sm">
        <Link href={`/${dex}`} className="hover:text-ink">
          ← {dexName}
        </Link>
        <span className="flex gap-5">
          {previous && (
            <Link href={`/${dex}/${previous.number}`} className="hover:text-ink">
              ← <span className="font-mono text-xs">{dexNo(previous.number)}</span>{' '}
              {ko(previous.species)}
            </Link>
          )}
          {next && (
            <Link href={`/${dex}/${next.number}`} className="hover:text-ink">
              {ko(next.species)} <span className="font-mono text-xs">{dexNo(next.number)}</span> →
            </Link>
          )}
        </span>
      </nav>

      {/* A file cannot tell ?form= from ?gender=, so every look is drawn here
          and the browser shows the one the address asks for. */}
      <ShinyChoice forms={forms.data.map(({ species: f }) => [f.slug, f.id])}>
        {forms.data.flatMap(({ ko_description, en_description, species: p }) => {
          const sprites = p.sprites as {
            artwork?: string
            artwork_shiny?: string
            artwork_female?: string
            artwork_shiny_female?: string
          }
          const description = ko_description ?? en_description
          const stages = stagesOf(p.id)
          const statTotal = STATS.reduce((sum, [key]) => sum + p[key], 0)
          // Only where she looks different; elsewhere ?gender=female changes nothing.
          const genders = sprites.artwork_female ? [false, true] : [null]
          return genders.map((female) => (
            <Shown key={`${p.id}-${female}`} forms={slugs} form={p.slug} female={female}>
              <header className="flex flex-col items-center gap-4 lg:flex-row lg:gap-8">
                <Sprite
                  name={ko(p)}
                  normal={female ? sprites.artwork_female : sprites.artwork}
                  shiny={female ? sprites.artwork_shiny_female : sprites.artwork_shiny}
                />
                <div className="flex flex-col gap-2 self-stretch lg:self-auto">
                  <p className="text-muted font-mono text-xs tabular-nums">
                    {dexName} {dexNo(n)}
                  </p>
                  <h1 className="flex items-center gap-2 text-3xl font-semibold tracking-tight">
                    {ko(p)}
                    {(manyForms || isStage(p)) && (
                      <span className="text-muted text-base font-normal tracking-normal">
                        {formName(p)}
                      </span>
                    )}
                    <FormMarks id={p.id} size="lg" />
                  </h1>
                  <p className="text-muted text-sm">
                    {p.ko_genus ?? p.en_genus}
                    {p.category && ` · ${CATEGORIES[p.category]}`}
                  </p>
                  <p className="flex gap-1">
                    {[p.type1, p.type2]
                      .filter((t): t is string => !!t)
                      .map((t) => (
                        <TypeChip key={t} id={t} name={types.get(t) ?? t} />
                      ))}
                  </p>
                  {description && <p className="mt-2 max-w-xl leading-relaxed">{description}</p>}
                </div>
              </header>

              {looks.length > 1 && (
                <section className="space-y-3">
                  <h2 className="text-muted text-sm font-medium">모습</h2>
                  <ul className="grid grid-cols-3 gap-2 lg:flex lg:flex-wrap">
                    {looks.map((look) => (
                      <li key={look.key}>
                        <LookLink
                          href={look.href}
                          aria-current={
                            look.id === p.id && look.female === !!female ? 'page' : undefined
                          }
                          className="border-line hover:border-line-strong aria-[current=page]:border-accent relative flex h-full flex-col items-center gap-1 rounded-lg border px-1 py-2 text-center text-[13px] lg:w-26"
                        >
                          <span className="absolute top-1 right-1">
                            <FormMarks id={look.id} />
                          </span>
                          <span className="grid size-24 place-items-center rounded-md">
                            <FormSprite src={look.src} shiny={look.shiny} />
                          </span>
                          {look.label}
                        </LookLink>
                      </li>
                    ))}
                  </ul>
                </section>
              )}

              <section className="grid gap-10 lg:grid-cols-2">
                <div className="space-y-3">
                  <h2 className="text-muted text-sm font-medium">정보</h2>
                  <dl className="grid grid-cols-[4.5rem_minmax(0,1fr)] gap-y-2 text-sm">
                    <dt className="text-muted">키</dt>
                    <dd className="font-mono text-[13px]">{(p.height / 10).toFixed(1)} m</dd>
                    <dt className="text-muted">몸무게</dt>
                    <dd className="font-mono text-[13px]">{(p.weight / 10).toFixed(1)} kg</dd>
                    <dt className="text-muted">성비</dt>
                    <dd className="font-mono text-[13px]">{genderRatio(p.gender_rate)}</dd>
                    <dt className="text-muted">포획률</dt>
                    <dd className="font-mono text-[13px]">{p.capture_rate}</dd>
                    <dt className="text-muted">부화</dt>
                    <dd className="font-mono text-[13px]">{p.hatch_counter} 사이클</dd>
                    <dt className="text-muted">첫 등장</dt>
                    <dd className="font-mono text-[13px]">{p.generation}세대</dd>
                  </dl>
                </div>
                <div className="space-y-3">
                  <h2 className="text-muted text-sm font-medium">종족값</h2>
                  <dl className="grid grid-cols-[4rem_2rem_minmax(0,1fr)] items-center gap-x-3 gap-y-2 text-sm">
                    {STATS.map(([key, label]) => (
                      <div key={key} className="contents">
                        <dt className="text-muted">{label}</dt>
                        <dd className="text-right font-mono text-[13px]">{p[key]}</dd>
                        <dd>
                          <ProgressBar value={p[key]} max={180} label={label} />
                        </dd>
                      </div>
                    ))}
                    <dt className="text-muted border-line border-t pt-2">합계</dt>
                    <dd className="border-line border-t pt-2 text-right font-mono text-[13px] font-medium">
                      {statTotal}
                    </dd>
                    <dd className="border-line h-full border-t" />
                  </dl>
                </div>
              </section>

              {stages.some((s) => s.next.length > 0) && (
                <section className="space-y-3">
                  <h2 className="text-muted text-sm font-medium">진화</h2>
                  <Family stages={stages} current={p.id} />
                </section>
              )}
            </Shown>
          ))
        })}
      </ShinyChoice>
    </main>
  )
}
