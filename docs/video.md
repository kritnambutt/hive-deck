# Video generation

Agents make short video clips from words, or from a first frame, with `office-video`. The same
command works whatever makes the clip: Wan 2.2 5B on the Mac comes with the office, and any other
generator plugs in as a command, so a paid service can be added later without changing anything
else.

## Wan 2.2 5B on the Mac

**Settings › Marketplace › Video generation** installs it (a Mac with Apple silicon; 24 GB of memory
is enough): uv, [mlx-video](https://github.com/Blaizzy/mlx-video) (Apple's MLX running Wan, MIT),
Wan 2.2 TI2V-5B's weights converted to MLX at 8 bits (19.6 GB, Apache-2.0, kept in
`~/agent-office/.agent-office/models/wan2.2-ti2v-5b-mlx-q8`), ffmpeg, and a skill that teaches
agents to plan shots, write prompts and join clips. The first clip also fetches Wan's tokenizer
(a few MB) from Hugging Face.

It makes 720p clips of up to 5 seconds, without sound, free and offline. It is slow on a laptop: on
an M4 Pro with 24 GB, a 4-second 720p clip at 10 steps took 51 minutes (36 denoising, 15 decoding),
because Wan needs more memory than that and the Mac swaps. So agents draft first with
`--quality draft`, which makes the clip at about 480p (`864x480`, or `480x864` standing up) with 12
steps, and make the keeper at the size they asked with `normal` (20 steps) or `best` (40). A
4-second draft took 26 minutes on that Mac (16 denoising, 10 decoding) and moves. The office decodes
in small tiles (`--tiling aggressive`), which took the most memory a clip uses from 35.7 GB to
19.7 GB and decoding about a quarter faster. Quit other big apps while a clip is being made. Removing the preset's items takes the weights and
mlx-video away again.

Wan 2.2's own negative prompt (a Chinese one that keeps out still, motionless pictures, among other
things) always goes first; a `--negative` is added after it rather than replacing it. Before, a
`--negative` replaced it and clips came out standing almost still.

Wan does what the words say, so a clip only moves if the prompt says what moves: write the action
as verbs ("the ninja slowly draws his katana, clothes whip in the wind, rain splashes in puddles,
the camera slowly pushes in"), keep the people big enough in the frame to see them move, and leave
out words like "static shot", "stand still" or "frozen" unless that's the point.

## The command

Every worker has `office-video` (in `~/agent-office/.agent-office/bin`, like the other office
commands), and `agent-office office-video` is the same from a terminal:

```sh
office-video list                       # the generators; → marks the one in use, and what each is missing
office-video use <id>                   # use that one from now on
office-video generate --prompt "a cat on a tin roof at dusk, slow push in" --out shots/01.mp4 \
  [--image first-frame.png] [--seconds 3.4] [--size 1280x704] [--quality draft|normal|best] \
  [--seed 42] [--negative "…"] [--with <id>]
```

`--size` is `WIDTHxHEIGHT`, each a multiple of 32 between 256 and 1920 (`704x1280` stands up).
`--seconds` is at most 5; longer videos are several clips joined with ffmpeg.

## Plugging in another generator

Generators other than Wan go in `~/agent-office/.agent-office/video.json`, as the command that makes
one clip:

```json
{
  "use": "my-veo",
  "generators": [
    {"id": "my-veo", "title": "Veo with my own key", "fps": 24,
     "command": ["/usr/local/bin/veo-clip", "--prompt", "{prompt}", "--image", "{image}", "--out", "{out}"]}
  ]
}
```

An argument can use `{prompt}`, `{negative}`, `{image}`, `{out}`, `{width}`, `{height}`, `{seconds}`,
`{frames}` (always 4n+1), `{seed}` and `{steps}`. An argument that is only a placeholder with
nothing in it (no `--image` given, say) is left out together with the flag before it. A generator
with the id `wan22-5b` replaces the built-in one. `use` is the one agents get; without it, the first
one that's ready.

Google AI Pro's Veo is only in Google's own apps (Flow and Gemini), with no API, so the office
doesn't drive it. Veo or Gemini Omni through the Gemini API or Vertex AI cost money per second and
would be plugged in here with your own key.
