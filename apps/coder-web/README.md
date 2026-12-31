# PokeGosu Coder

Raise Pokémon with the tokens your coding agent spends.

PokeGosu Coder counts the tokens your coding agent uses on every machine you work on, and turns them into experience for your Pokémon. Work on a laptop, a server and a container, and it all goes to the same box. It reads Claude Code, Codex and Antigravity.

The hours you code earn points too. You earn some yourself, and Pokémon of Lv.50 and up earn more on requests from other Pokémon, the more the better their types would hit the one asking. Any Pokémon may ask, legendary and mythical ones less often than the rest. Now and then the one asking is shiny: its request is done in half the time and pays as much. Points buy evolution items and regional eggs in the shop, and, once, a Shiny Charm, which doubles the odds that the eggs you get from then on are shiny.

Points also buy things to use up on requests. Moomoo Milk has the Pokémon on a request finish two hours sooner, for the same pay, so it is worth it where an hour pays well. A ball can be handed to the one asking whenever it is on the board: it may give back an egg in it, as often as the games would have it caught, holding the first Pokémon of its line, shiny if it is. The Pokémon that hatches keeps the ball. No ball is for nothing: every 300 handed over, whoever they went to, brings a Master Ball, which always gets an egg. A Great Ball counts as two and an Ultra Ball as three.

Pokémon evolve as in the games wherever the game can tell, at your own time of day. What it cannot see is asked another way: a trade is a Linking Cord or the item it would hold, a place is a stone, friendship grows with levels and time as your partner, a move known is a request done of its type, and the party is your box. A Pokémon that needs another in the box, as Mantyke needs a Remoraid, takes any of its line, and with none there may give that one's egg in place of its Lv.50 egg.

## Getting started

Sign in at [pokegosu.com](https://pokegosu.com). Then, on each machine you code on, install the command line, enrol the machine in your account, and have your agent run the sync:

```sh
curl -fsSL https://pokegosu.com/install-cli.sh | sh
pokegosu auth login
pokegosu coder hook install claude-code   # and/or codex, antigravity
```

From then on, every session on that machine reports as it goes, and [coder.pokegosu.com](https://coder.pokegosu.com) is where you play. Codex asks you to trust its hooks the next time it starts; they run once you do. To see what a machine would send without sending it, run `pokegosu coder scan`.

Other ways to install, and how to uninstall, are in the [command line's README](../cli/README.md).

## What leaves your machine

Only how many tokens were used, per hour and per agent. Your prompts, your code, file and project names, and the logs themselves stay on the machine.

Token counts are read from your agent's own logs and can differ from what your provider bills.
