# Model service: faster answers, several people at once

Plan for the box's model service (`packages/zoomriya-model`). Follows OS-21 in [design.md](design.md) §12. Every item either lets the model serve several people at once, gets first words out sooner, or is measured first. Myira's own side (fewer model calls, answers without the model) is planned with Myira. Reviewed 28 November 2026.

"The 10 rule checks" below are the 10 answer-quality checks used for OS-21: a change that saves time must still pass them.

## 1. Goal and limits

| Goal | Target on the M6 |
|---|---|
| First milestone | 3 members asking at once: first words under 2 s on the common paths, no background job slowing them |
| Several people at once | Everyone makes progress together and nobody holds the model; each answer is a little slower than alone. Larger numbers only from M6 measurements |
| First words | Under 2 s for a family question, with others asking |
| One person | At least as fast as today |
| Limits | One chat model (Gemma 4), `MemoryMax=8G`, no network (its socket only) |

## 2. Today

### The box

| Part | Value |
|---|---|
| Box | GMKtec M6 Ultra: Ryzen 5 7640HS (6 cores), Radeon 760M, 16 GB DDR5-4800 |
| Model | Gemma 4 E2B in Google's QAT Q4_0 with its drafter 2 ahead (since 15 December 2026, from the M6); E2B `Q4_K_M` from lmstudio-community as the backup; vision file `mmproj` BF16 (~1 GB) on the CPU. E4B waits for the 32 GB hardware |
| llama-server ([llama.go](../packages/zoomriya-model/src/llama.go)) | `--parallel 6 --kv-unified --swa-full`, `--ctx-size 16384`, `q8_0` cache with `--flash-attn on`, Vulkan, `--reasoning off`, mmap on, no `--mlock` (since 28 November 2026; was `--parallel 2`, 8,192 tokens, f16) |
| Turns queue ([turns.go](../packages/zoomriya-model/src/turns.go)) | Up to 3 members at once, one background job only while no member waits, overnight on a quiet model, 6 in all; a member with an answer under way lets other members first; a model switch waits for every answer (since 28 November 2026; was one at a time) |
| Engine ([engine.go](../packages/zoomriya-model/src/engine.go)) | `cache_prompt: true`, streaming, stops on cancel; passes who asked (the token's subject, never stored) to the queue |

### Engine choice

| Engine | Licence | Radeon 760M | Decision |
|---|---|---|---|
| llama.cpp | MIT | Yes (Vulkan) | **Keep**: batches several people in one model |
| vLLM, SGLang | Apache-2.0 | No (CUDA/ROCm only) | Not used |
| Ryzen AI NPU (XDNA 1) | — | No llama.cpp backend; Linux runtimes are XDNA 2 only; ~7× slower than the 760M in tests | Not used; check yearly (llama.cpp issue #21725) |

## 3. Several people at once

Built 28 November 2026: M-1 to M-5, and the queue's half of M-6. Settings: `ZOOMRIYA_MODEL_SLOTS` (6), `ZOOMRIYA_MODEL_MEMBERS` (3), `ZOOMRIYA_MODEL_CONTEXT` (16384), `ZOOMRIYA_MODEL_CACHE` (`q8_0`, or `f16`). Checked on a development PC (Intel graphics, E2B): 3 questions at once all answered, the slowest in 4.7 s against 1.6 s alone. That PC's graphics cannot run flash attention, so llama.cpp turned it off and the answers stayed correct; the M6's numbers are still to measure (T-2, T-6, T-7).

| # | Change | Where | Gain |
|---|---|---|---|
| M-1 | Turns lets up to N `interactive` askers in at once (start with 3; raise only when T-2 supports it) | turns.go | 3 answered together |
| M-2 | Background keeps one slot, only when no member is waiting | turns.go | Members never wait for background jobs |
| M-3 | `--parallel` 6 at 16 GB, `--kv-unified` kept | llama.go | Capacity, not a promise: 3 members + tool picks + 1 background |
| M-4 | `--ctx-size` raised so long prompts do not push out others' saved beginnings | llama.go | Reuse keeps working |
| M-5 | `q8_0` cache with `--flash-attn on` | llama.go | Half the cache memory, more slots (measure quality) |
| M-6 | **Fair share**: one slot per member; callers send long jobs (summarise, translate) as `background` when others wait | turns.go | Nobody blocked |
| M-7 | **Night uses every slot**; back to one the moment a member asks | turns.go | Night work several times sooner |
| M-8 | **Long prompts in small pieces** (`--ubatch-size`), or sent as `background` by the caller | llama.go | Others keep getting words (measure) |
| M-9 | Prompt-lookup drafting for answers that repeat the prompt | llama.go | Faster summaries and quotes (measure) |

| Term | Meaning | Start (16 GB) |
|---|---|---|
| Model slots | Requests the model server can keep active | 6 |
| Interactive members | Members whose answers the model writes at the same time | 3 |
| Background slots | Summaries, picture descriptions, night work | 1 by day, all free slots at night |

A slot is capacity, not a speed promise. With more people, total output rises, but each person gets words a little more slowly and long prompts delay first words. Two model copies would be slower still.

## 4. First words sooner

| # | Change | Gain |
|---|---|---|
| W-1 | **Read ahead** (later; short-lived, cancellable, per member): a caller sends the start of a prompt (rules + digest + history + draft) into a free slot before the question is sent | First words almost at once (measure) |
| W-2 | **Streaming checked** in every caller and Box Desktop | Words shown as written |
| W-3 | **`--mlock`** (with `LimitMEMLOCK=infinity`; check the system call filter), no swap for the model, shader cache kept. **Built 28 November 2026** (`@memlock` is in `@system-service`; `ZOOMRIYA_MODEL_MLOCK=false` turns it off) | No slow answer after idle (measure) |
| W-4 | **Warm-up** request after the model loads. **Built 28 November 2026**: one token, as `background`, so a member who asks first goes first | First member not slowed |
| W-5 | **In-memory prompt store** (`--cache-ram`), RAM only, cleared at restart. llama-server knows nothing of members or sign-outs, so clearing a member's saved prompts at sign-out needs a model-service call that callers send at sign-out; check that llama-server's slot erase also clears `--cache-ram` entries, otherwise the store is cleared whole | Returning to a chat starts at once (32 GB; measure) |
| W-6 | **Vision**: smaller pictures before description; test a Q8_0 `mmproj`; with 32 GB, vision on the 760M. Vision always stays on | Faster descriptions, memory freed (measure) |

## 5. Hardware and settings

| # | Change | Gain |
|---|---|---|
| H-1 | **32 GB dual channel**: 2 × 16 GB DDR5-5600 (best; check the BIOS runs 5600) or a matching 4800 stick; never mixed speeds | Up to ~2× memory speed if single channel now; more slots |
| H-2 | **Graphics memory**: BIOS UMA size and the kernel GTT limit (`ttm.pages_limit`) | Bigger context and more slots on the 760M (measure) |
| H-3 | **Power and heat**: BIOS performance mode, fan curve, `amd-pstate` performance, clear vents | Steady speed under load (measure) |
| H-4 | **Model files**: Google's QAT Q4_0 (not a plain Q4_0) vs Q4_K_M vs Unsloth UD-Q4_K_XL vs IQ4_XS vs Q5. IQ quants are often slower on CPU and Vulkan, so smaller is not enough. E2B QAT Q4_0 (`google/gemma-4-E2B-it-qat-q4_0-gguf`) about 6% faster than Q4_K_M on a CPU, answers as good (§6.1) | Fastest file that passes the 10 rule checks (confirm on the M6) |
| H-5 | **Settings chosen by the box**: CPU only, 760M + 16 GB, 760M + 32 GB, picked from detected hardware. **Built 28 November 2026** as starting points (under 12 GB: 3 slots, 2 members; CPU only: 4, 2; 16 GB: 6, 3; 32 GB: 8, 3), each still set by the environment; the M6's numbers replace them | Each box runs its fastest tested settings |

| Setting | 16 GB | 32 GB |
|---|---|---|
| `MemoryMax` | 8G | 14G |
| UMA | Default | 8 GB if allowed |
| `--parallel` (slots) | 6 | 8, after measuring |
| Interactive members | 3 | Raised only from measurements |
| `--ctx-size` | As measured | Larger only if T-5 shows a gain |
| Cache | `q8_0` | f16 if as fast; `q8_0` for more slots |

## 6. Drafting models

One chat model only (Gemma 4 E2B or E4B). These only help it write faster.

| # | Model | Size | Licence | Use |
|---|---|---|---|---|
| S-1 | Gemma's own MTP drafter: `google/gemma-4-E2B-it-assistant`, and `…-qat-q4_0-unquantized-assistant` for the QAT file (published April 2026; we convert it ourselves) | 98 MB (q8_0) | Apache-2.0 | Faster writing on the 760M? Slower on the CPU (§6.1). **Built 10 December 2026**; on by default since 15 December (2 ahead, the M6's fastest): installed beside its model as `drafter-<model file>`, `ZOOMRIYA_MODEL_DRAFT` = words guessed ahead (0 off, up to 4) |
| S-6 | E2B drafts for E4B (32 GB only) | ~3 GB | Apache-2.0 | Keep only if faster with 3+ askers (measure) |

### 6.1 Tried on the development PC (10 December 2026, E2B)

i9-12900HK, CPU only, 6 threads, the box's llama-server flags (6 slots, 16,384 shared, `q8_0` cache, `--swa-full`, no vision file). zoomriya-bench's 10 questions and rules, `temperature 0`, 1 person then 3 at once, two rounds in opposite order. Drafter: `--spec-type draft-mtp --spec-draft-model <file> --spec-draft-n-max N`.

| Setup | 1 person, tok/s | 3 at once, tok/s each | Guesses kept | Memory |
|---|---:|---:|---:|---:|
| Q4_K_M (today) | 20.6 | 12.3 | — | 4.48 GiB |
| QAT Q4_0 | 21.9 | **13.1** | — | 4.49 GiB |
| QAT Q4_0 + QAT drafter, 1 ahead | 21.3 | 11.1 | 51% | 4.73 GiB |
| QAT Q4_0 + QAT drafter, 2 ahead | 20.1 | 10.8 | 40% | 4.75 GiB |
| QAT Q4_0 + QAT drafter, 3 ahead | 20.3 | 7.7 | 30% | 4.74 GiB |
| Q4_K_M + drafter, 2 ahead | 20.3 | 10.1 | 45% | 4.70 GiB |

| Finding | Detail |
|---|---|
| QAT Q4_0 | About 6% faster than Q4_K_M with 1 person and with 3, same memory. Answers read as well or better (fractions, bedtime and the polite rewrite clearer; none worse) |
| Drafter on the CPU | No gain with 1 person, 15–40% slower with 3; Myira's short answers keep only 30–51% of its guesses. The CPU is already busy with the batch, so checking guesses costs more than they save |
| Same answers | QAT with the QAT drafter gave the very same answers as without (10 of 10). Q4_K_M with the plain drafter changed 4 of 10 slightly (batched sums round differently) |
| Conversion | Our pinned llama.cpp's `convert_hf_to_gguf.py`; Google's tokenizer files need `transformers` 5 (the pinned 4.57 fails) |
| Still to measure on the M6 | Copy the drafter to `/data/models/llms/drafter-gemma-4-E2B-it-Q4_K_M.gguf`; `zoomriya-bench model` runs `draft-1` and `draft-2` with 1 and 3 people on Vulkan; QAT Q4_0 with Google's QAT vision file (941 MiB). Keep the drafter only if it is not slower with 3 |

## 7. Tools and licences

New tools: any open licence; MIT, Apache-2.0 or BSD first where one exists, so the same tool also works for the apps. Check each against the exact version and add it to [licences.md](licences.md).

| Tool | Licence | Use | On the box? |
|---|---|---|---|
| llama.cpp (llama-server) | MIT | The model engine | Yes |
| llama-bench, vegeta | MIT | Speed and load tests | Test image only |
| btop | Apache-2.0 | Live CPU, memory and process view (instead of htop, GPL) | Test image only |
| `/sys/firmware/dmi/tables/DMI`, `/sys/class/dmi/id` | Kernel files | BIOS and RAM sticks (size, rated and running speed), read by `zoomriya-bench` itself (instead of dmidecode, GPL) | Test image only |
| `/sys/class/hwmon`, `/sys/class/drm` | Kernel files | Temperatures, fans, clock speed, graphics memory, read by `zoomriya-bench` (instead of lm-sensors, GPL) | Test image only |

## 8. Measuring

### 8.1 What to measure

| # | Test | Record |
|---|---|---|
| T-1 | **Timing for every request** (first, before any change) | Priority, queue wait, prompt and reused tokens, first words, words per second |
| T-2 | 1, 3, 5, 10 people asking | First words and words per second each, total |
| T-4 | Long prompt (~7,000 tokens) with 3 others | Fits; others keep getting words |
| T-5 | Context vs slots, batch sizes (`--batch-size`, `--ubatch-size`), at 16 and 32 GB | Pick N and H-5 settings |
| T-6 | Memory under load, raised one step at a time | Process + graphics memory against `MemoryMax` |
| T-7 | Cache types, model files, drafting (M-9, S-1, S-6) | Speed with 1 and 3+ askers, 10 rule checks |
| T-8 | CPU only | Same tests |
| T-9 | First answer after boot, idle, restart | W-3, W-4 |
| T-10 | 30 minutes with 3+ askers | Clock speed, temperature, words per second |

T-3 (share of questions answered without the model) is measured by Myira. Pick N: the largest number where 3 people each still get first words under 2 s.

### 8.2 Where

| Test | Dev box | M6 prototype |
|---|---|---|
| Code works; answer quality (10 rule checks) | Yes | Confirm |
| Speed, memory, slots, heat, 16 vs 32 GB | Before/after only | **Real numbers** |

### 8.3 Test image (prototypes only, never shipped)

Built 28 November 2026: `scripts/build-image.sh --test` (password from `ZOOMRIYA_TEST_PASSWORD`, or asked) gives `build/image/zoomriya-os-test.raw`; the bench is `packages/zoomriya-bench`. A normal build reads the image's package list (mkosi's manifest) and fails if `zoomriya-bench`, `btop`, `foot` or `grim` is in it. The test members go in `/etc/zoomriya-bench/members` after the first setup. `zoomriya-bench model` changes the model service's settings with a drop-in in `/run` and restarts it; it is removed at the end.

| Part | How |
|---|---|
| Build | Separate test option in mkosi; a release check fails if any of it is in the normal image |
| Terminal | A window over Box Desktop (**Ctrl+Alt+T**, foot) as `tester` with `sudo` |
| Screenshots | `box-screenshot` (grim) captures the box's own screen; `scripts/box-screenshot.sh` from the PC |
| Install | `scripts/build-installer.sh --test`: the installer carrying the test image |
| Tools | `zoomriya-bench` (with its own sensor and RAM reading), llama-bench, the load script, `btop` |
| Marked | "Test build, not for families" on every Box Desktop screen (`/etc/zoomriya/test-build`) |

| Command | Does |
|---|---|
| `zoomriya-bench all` | Every test in §8.1 |
| `zoomriya-bench load 3` | 3 test members (also 1, 5, 10) ask through the real path |
| `zoomriya-bench heat` | T-10 |
| `zoomriya-bench model` | T-5, T-7 (slots, cache, context, CPU only, drafter 1 and 2 ahead) |
| `zoomriya-bench cold` | T-9 |

Results go to `/data/bench/<date>/` and a USB stick if plugged in, with the image, BIOS and RAM (`box.json`, read by `zoomriya-bench` from the firmware's tables).

Prototype steps: BIOS settings (UMA, power mode, Wi-Fi/Bluetooth off, password) → install the test image, first setup, 10 test members (Emma, Sam, Maya…) → `zoomriya-bench all` before and after each change → repeat with 32 GB → choose H-5 settings from these numbers.

### 8.4 Tests in code

| Test | Where |
|---|---|
| N askers at once; N+1th waits; background waits for members; overnight uses free slots | turns_test.go |
| llama-server flags | llama_test.go |
| A member's saved prompts cleared at sign-out (W-5) | engine_test.go (new, with W-5) |

## 9. Order of work

| Step | Work | Items | Expected gain |
|---|---|---|---|
| 1 | Measure today's model service, build the bench | T-1, T-2, T-4, T-6, T-9 on the M6. Built: test image, `zoomriya-bench` | Know where the time goes |
| 2 | Controlled concurrency | M-1–M-6 (3 members first), T-2 and T-6 again | The first milestone (§1) |
| 3 | Hardware and model settings | H-1–H-4, W-2, S-1, T-5, T-7, T-8, T-10 on the M6. Built: H-5, W-3, W-4 | More slots, faster writing |
| Later | Only if measurements call for it | W-1, W-5, W-6, M-7–M-9, S-6, larger context, 8 slots | Smaller gains, more complexity |
