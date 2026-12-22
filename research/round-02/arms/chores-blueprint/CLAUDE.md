# Architecture

Before writing code, read `.otto/blueprint.yaml` and split the application into its modules. Record the plan in `.otto/modules.yaml` (module, job, depends_on, choice: standard library, package or build).

- Build in stages: foundation (config, logging, data model, tests), frame (interfaces with stubs), systems (persistence, auth), enclosure (routes, access checks, errors, pages), fixtures (features).
- Each module has one job and a small interface written in this project's terms. Only one module may import a given third-party package.
- Dependencies point one way. Features use persistence and auth through their interfaces and do not import each other.
- Prefer the standard library and mature packages over writing your own, above all for password hashing.
- Test each module through its interface. Keep it small: do not add a module without a distinct job.
