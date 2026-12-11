# How to use eaprofile

`eaprofile` builds a per-session **business profile table** (reclaimable / elastic / job property / …) so other plugins can stop reading business fields from community `api` types.

Full design, review checklist, and roadmap: [`../design/eaprofile.md`](../design/eaprofile.md).  
Preemptor gate + delay cut (PR5): [`../design/preemptor-gate.md`](../design/preemptor-gate.md).  
Migration plan: [`../upgrading.md`](../upgrading.md).

## Enable

Add the plugin in **tier1, before `capacity`**:

```yaml
tiers:
- plugins:
  - name: eaprofile
  - name: task-property
  - name: capacity
  # ...
```

Without this line, `profile.Of` / `QueueOf` fall back to parsing annotations directly, but the **preemptor gate** (below) is not registered, so the preempt action no longer filters reclaimable preemptors / queues without victims. Keep `eaprofile` enabled wherever `preempt` runs.

## Preemptor gate

`eaprofile` registers an `ActionExcludedFn` that rejects preemptors for the `preempt` action when the job is reclaimable, or the queue has neither `enable-preempt-low-priority` nor any reclaimable/elastic job. It requires `enableActionExcluded` (default on) in the plugin option. Disable with:

```yaml
tiers:
- plugins:
  - name: eaprofile
    arguments:
      eaprofile.preemptor-gate: false
```

Default is `true`. It only votes Reject/Abstain (never Permit).

## Constraints

- Must run earlier than `capacity` in the same tier.
- Do not place victim plugins (`Preemptable` / `Reclaimable`) in a later tier after `eaprofile` once victim hooks are enabled (see design doc).

## Verify

```bash
# unit tests
go test ./pkg/scheduler/plugins/eaprofile/ -count=1

# optional: look for build log at -v=4
# eaprofile: profile build done: jobs=...
```

## Rollback

Remove `name: eaprofile` from the scheduler config, or roll back the image. Note: after PR5 the preempt action relies on the eaprofile gate; removing the plugin re-enables preempting for reclaimable jobs.
