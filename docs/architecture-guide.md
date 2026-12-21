# Building an app from parts

A guide for people who build software with coding agents and don't have a software engineering background. The technical version is in [registry-spec.md](registry-spec.md), section 3.5.

## Think of building a house

Nobody builds a house by finishing one room at a time, from bare ground to painted walls. The work goes in an order, and each trade can do its job because it knows where the others will connect.

| Stage | In a house | In an app | Done when |
| --- | --- | --- | --- |
| 1. Foundation | Site plan and concrete | What the app is for, what information it keeps, settings, logging, tests | The empty app starts and its tests run |
| 2. Frame | Studs and beams that fix where each room goes | The list of modules and the connection points between them, with stand-ins behind each one | The app runs end to end using stand-ins |
| 3. Systems | Plumbing and electrical, before the walls close | Saving data, storing files, network calls, sign-in, notifications | Each stand-in is replaced by a real module, one at a time |
| 4. Enclosure | Walls, floors, ceilings and roof | Screens or pages, navigation, permissions, error handling | Someone can move through the whole app safely |
| 5. Fixtures | Kitchen, bathrooms, outlets and lights | The features people came for, connected to the systems behind the walls | Each feature works on its own |

Plumbing goes in before the kitchen, so the sink only has to connect to a pipe that is already there. Sign-in works the same way: add it at stage 3, and every later feature can ask "who is this person?" without solving the problem again.

The comparison has a limit. Software is easier to change than a house, so you don't have to plan every room first. Take one small feature through all five stages, then add more fixtures.

## What a module is

A **module** is one part with one job, such as sign-in or saving data. An **interface** is the agreed connection point, like a wall outlet. A lamp needs to know the shape of the outlet, not how the wiring runs.

A stable interface gives you three things:

- **You can work on one part at a time.** The agent needs to understand that part and its connections, not the whole app.
- **You can replace a part.** Change the module behind the outlet and the rest of the app doesn't notice.
- **You can find the problem.** Each part has its own tests, so a failure points to one place.

## Buy the parts that already exist

You wouldn't make your own circuit breaker. For most modules, choose in this order:

1. **What the platform already includes.** macOS, Windows, Linux and programming languages come with many modules.
2. **A mature package that people maintain.** Its authors have already met problems you haven't thought of, and they keep fixing it.
3. **A shared package that is still being built.** Someone has started on what you need and wants help.
4. **Your own code.** Save this for what makes your app different.

A package is not automatically reliable. Look for recent releases, real users and a suitable license, and keep it up to date. Be especially reluctant to write your own sign-in, encryption or payment code.

## What to ask your agent

- "Before writing code, list the modules this app needs and what each one is responsible for."
- "For each module, check what the platform and existing packages already provide."
- "Describe the interface between these two modules in plain words."
- "Get the app running with stand-ins first, then replace them one at a time."
- "Work only on this module. Tell me if its interface has to change."

## Signs that the parts are tangled

- A small change breaks something unrelated.
- The agent has to read most of the project to change one screen.
- The same job, such as checking who is signed in, is done in several places.
- You can't say in one sentence what a part does.

When you see these, stop adding features and ask the agent to separate one module and give it a clear interface.
