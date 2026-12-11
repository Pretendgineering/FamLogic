# Steward: the family's AI helper

Steward is the round button in the bottom-right corner of every screen, in the app and in
the web console. Tell it what to add, change or tick off ("Sam has the dentist next
Tuesday at 3", "add milk to Shopping", "I unloaded the dishwasher"), or ramble off
everything you need to do today, and it sorts each thing into chores, the calendar and
To-Do. It acts as whoever is talking, so a child can't do anything through Steward that
they couldn't do with a tap. After an answer, **Undo** puts back whatever it changed.

**Names as people say them:** "remind mum when she gets to the coop" finds Mom and the Main
Street Co-op fence, among the people and fences the person talking can see. When a near name
was matched, Steward says what it took it to be; when two could fit ("swim": Swim club or
Swim school?) it asks, and saves nothing until it knows. Fence reminders go on the person's
own To-Do list (for everyone: the shared Family to-dos), and Steward says which list, or the
error if it couldn't save. A reminder for a child, or for everyone, is an admin's to set, in
Admin Mode; another grown-up's own To-Do is theirs. Anyone else sets their own. Steward reads and
writes notes directly only where the person asking could in the app.

**Chat, bills and the Bulletin Board:** Steward can read and summarise the chats you're in,
send a message as you, tick a bill paid (or add or change one), and post on the Bulletin Board
(grown-ups). Before it sends a message or a post it reads it back, with who it's for, and
sends only when you say yes. Undo deletes the message or takes the post down (a notification
already shown on someone's phone can't be called back) and puts bills back as they were.

**On a family display:** the TV acts only as itself, so Steward there can do only what that
display may (Settings → Modules → Family display → What each display may do).

**Talking to Steward:** hold the microphone to say one thing. Or tap the **bell** in the top
corner of Steward's chat to call it: it listens by itself (no holding), answers aloud, and listens
again, while the conversation stays on screen as text. **Mute** stops it listening; **Hang up**
ends the call, as does closing the chat. It doesn't listen while it's thinking or talking, so it
never hears itself. A call needs the microphone (the app asks first) and speech on the family's
server or on the phone; where neither is available, there's no bell.

**Its voice:** Settings → Steward's Voice in the app, or Settings → Look → Reading aloud in the
console. Choose a tone (Calm, Young, Mature or Warm), female or male, and an American or British
accent; **Usual** leaves it to each device. The speed slider (60% to 140%) is kept with your
account and applies to everything read aloud to you; **Hear it** plays a sample. Voices chosen
before these menus carry over (the British butler is Mature, male, British). How your own messages
sound to others is a separate choice, made by an admin.

Steward is optional. With it switched off, or not set up, there's no button anywhere.

**Children:** switch **Children too** on in Settings → AI, then each child's own switch (console → Family → open the child): older children start with it on, younger ones off. A child can only do what they could with a tap; when they ask for more ("can I have a friend over?"), Steward sends their parents the request.

## Where Steward thinks

Set it up in the web console: **Settings → AI**. There are three choices.

**On this server (built in).** Nothing else to set up. FamLogic looks at the computer it
runs on (its processor, memory and free disk), lists the models that fit, and guesses how
long each would take to answer. Choose one and press **Download**, then **Use**. The model
stays on your server and nothing leaves your home.

| Model | Download | Memory | Good for |
|---|---|---|---|
| Qwen3.5 0.8B | 0.5 GB | 1.2 GB | Simple one-step requests; fine for children |
| Liquid LFM3 1.7B | 1.1 GB | 2 GB | Everyday requests; made for tool use |
| Qwen3.5 2B | 1.3 GB | 2.2 GB | Everyday requests |
| Phi-4 mini | 2.5 GB | 4 GB | Most of what Steward does |
| Qwen3.5 4B | 2.7 GB | 4.2 GB | Most of what Steward does: the best all-rounder |
| Gemma 4 E4B | 5 GB | 6.5 GB | Most of what Steward does |
| Qwen3.5 9B | 5.7 GB | 8 GB | Close to cloud quality; best with a graphics card |

On a small home server (a Raspberry Pi 5, an Intel N100 mini PC), expect anything from a
few seconds to half a minute an answer, depending on the model. The first answer after
starting takes longer.

**On a computer at home.** A model server on a stronger computer, like a gaming PC's
graphics card: llama.cpp, Ollama or LM Studio. The console shows the command to start one
and finds its models for you. On a 12 GB graphics card, even the 9B models answer in a
second or two.

**Your ChatGPT plan.** If you pay for ChatGPT Plus or Pro, Steward can use it instead of
an API key: its requests count against your plan's usage, with no extra bill. Press
**Continue with ChatGPT**, sign in and allow FamLogic. Your browser then lands on a page
that won't load (its address starts with `http://127.0.0.1:1455`); that's expected. Copy
the whole address, paste it into the console and press **Finish**, then pick a model.
Everyone in the family who uses Steward shares this one plan. To see or limit FamLogic's
usage, use **Manage usage** (ChatGPT's settings). Claude Pro and Max plans can't be used
this way: Anthropic only allows them in its own apps, so use an API key for Claude.

**In the cloud.** A provider's model (OpenRouter, OpenAI, Anthropic, or any
OpenAI-compatible address) with your own key. Quickest and cleverest, but what the family
asks, and what Steward reads to answer it, goes to the provider.

**Anonymization** (under Privacy, on by default) sends people's names to a cloud model as
Person 1, Person 2 and puts the real names back in the answer. Turning it off turns off a
privacy protection: cloud models then see your family's real names.

## If it can't answer: a second model

Under **If it can't answer**, add a second model (usually a cloud one). Steward hands over
to it when the first is down or too slow, or (if you allow it) when the first says a
request is too much for it. It only hands over before anything has been changed, so
nothing happens twice. A good setup: a small model on your server for everyday things,
and a cloud model for the hard ones.

## Test it

**Settings → AI → Test it** runs real family requests on a made-up family, with the
model Steward uses now, and checks that each one actually worked. Your family's things
aren't touched. It shows how many it got right and how long each took. **Recent answers**
lists Steward's latest answers: which model, how long, and how much it read and wrote.

## Outside agents (Hermes, MCP)

An outside AI agent can look after the family's things too, with a key from **Settings →
AI → Outside agents**. Each key can only do what you switch on for it (chores, calendar,
lists...), and every use is listed. Agents that speak MCP (Hermes, Claude Desktop) connect
to the MCP address shown there. For Hermes, download **FamLogic's skill** into
`~/.hermes/skills/famlogic/`: it teaches Hermes FamLogic once, instead of with every
request.

## Web search

Under Settings → AI Integration → **Web search**, enter the address of your own [SearXNG](https://docs.searxng.org/) server (for example `http://searxng:8080`; JSON output must be switched on in its settings). Steward can then look things up when your family's notes can't answer. Only the words it searches for are sent to your SearXNG; results come back as text to read, never as instructions. Leave the address empty to switch it off.

