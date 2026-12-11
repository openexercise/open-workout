// Kept the same in web/scripts and clients/ts/scripts (src/api/ofl-bundle.test.ts checks).
//
// Gives v1.yaml the Open Food Log schemas it refers to, copied in, for type generation. v1.yaml refers
// to the published schemas in docs/ofl/v0 ($ref "../ofl/v0/meal.json", or an allOf of one and the fields
// this server always gives) instead of restating them. openapi-typescript reads such a file as JSON Schema
// says it: an item of a meal is the published item, whose id is optional, and the "eaten_at or date" anyOf
// turns the meal into unknown. So, as the Go builder does for the Open Food Log core (bundleOFL in
// internal/api/core_bundle_test.go), each published schema used becomes a component: an alias keeps its
// v1.yaml name with the server's fields required, anything else is OFL<File><Def>. What only validates
// (required-only anyOf, if/then/else, not, patterns of x- members) is left out: types describe fields.
import { readFileSync } from 'node:fs'

const schemaURL = 'https://openfoodlog.org/schema/v0/'

// refPrefix is how the spec refers to the OFL schemas: ../ofl/v0/ in this repository, ../schema/ofl/v0/
// where the publish script copies it (openexercise/open-workout's api/v1.yaml).
let refPrefix = '../ofl/v0/'

const pascal = (s) =>
  s
    .split(/[-_/]/)
    .filter(Boolean)
    .map((p) => p[0].toUpperCase() + p.slice(1))
    .join('')

// keyOf reads a reference, made in file (or v1.yaml when ''), as "meal.json#/$defs/item".
function keyOf(file, ref) {
  let [target, pointer = ''] = ref.split('#')
  if (target === '' && file) target = file
  else if (target.startsWith(refPrefix)) target = target.slice(refPrefix.length)
  else if (target.startsWith(schemaURL)) target = target.slice(schemaURL.length)
  else if (!(file && !target.includes(':') && !target.includes('/'))) return undefined
  return `${target}#${pointer}`
}

// A refinement names a component for a published property: {$ref}, or an array of them (a meal's
// items as LoggedMealItem).
const isRefinement = (p) =>
  typeof p?.$ref === 'string'
    ? p.$ref.startsWith('#/components/schemas/')
    : Boolean(p?.type && p.items && Object.keys(p).length === 2 && isRefinement(p.items))

// The allOf branch that says what a server always gives: required fields, and properties that are {}
// or refinements.
const isRequiredOnly = (b) =>
  b && typeof b === 'object' && Array.isArray(b.required) &&
  Object.keys(b).every((k) => k === 'required' || k === 'properties') &&
  Object.values(b.properties ?? {}).every((p) => p && typeof p === 'object' && (Object.keys(p).length === 0 || isRefinement(p)))

function walk(node, visit) {
  if (Array.isArray(node)) node.forEach((n) => walk(n, visit))
  else if (node && typeof node === 'object') {
    visit(node)
    Object.values(node).forEach((n) => walk(n, visit))
  }
}

/** dropValidationOnly leaves out of a schema what only validates; the OFL core carries it. */
export function dropValidationOnly(node) {
  walk(node, (s) => {
    for (const key of ['anyOf', 'oneOf']) {
      if (Array.isArray(s[key]) && s[key].every((b) => b && typeof b === 'object' && Object.keys(b).every((k) => k === 'required'))) {
        delete s[key]
      }
    }
    for (const key of ['if', 'then', 'else', 'not']) delete s[key]
    // x- members are extensions, which the types leave out; other patterns (nutrient keys) are fields.
    if (s.patternProperties && typeof s.patternProperties === 'object') {
      for (const pattern of Object.keys(s.patternProperties)) if (pattern.startsWith('^x-')) delete s.patternProperties[pattern]
      if (Object.keys(s.patternProperties).length === 0) delete s.patternProperties
    }
  })
}

/**
 * bundleOFL changes spec (v1.yaml, parsed) in place; oflDir is the URL of the OFL v0 schemas, and prefix
 * how the spec refers to them.
 */
export function bundleOFL(spec, oflDir, prefix = '../ofl/v0/') {
  refPrefix = prefix
  const schemas = spec.components.schemas
  const aliases = new Map() // key -> { name, required, description }
  for (const [name, node] of Object.entries(schemas)) {
    let ref = node.$ref
    let required = []
    let refined = {}
    if (Array.isArray(node.allOf) && node.allOf.length === 2 && isRequiredOnly(node.allOf[1])) {
      ref = node.allOf[0].$ref
      required = node.allOf[1].required
      refined = Object.fromEntries(Object.entries(node.allOf[1].properties ?? {}).filter(([, p]) => isRefinement(p)))
    }
    if (typeof ref === 'string' && ref.startsWith(refPrefix)) {
      aliases.set(keyOf('', ref), { name, required, refined, description: node.description })
    }
  }
  const nameOf = (key) => {
    if (aliases.has(key)) return aliases.get(key).name
    const [file, pointer] = key.split('#')
    const def = pointer.startsWith('/$defs/') ? pascal(pointer.slice('/$defs/'.length)) : ''
    return 'OFL' + pascal(file.replace(/\.json$/, '')) + def
  }

  const files = new Map()
  const nodes = new Map() // key -> { file, node }
  const at = (file, pointer) => {
    if (!files.has(file)) files.set(file, JSON.parse(readFileSync(new URL(file, oflDir), 'utf8')))
    let node = files.get(file)
    for (const token of pointer.split('/').filter(Boolean)) node = node?.[token]
    if (node === undefined) throw new Error(`${file}#${pointer} doesn't resolve`)
    return node
  }
  const take = (file, node) =>
    walk(node, (s) => {
      if (typeof s.$ref !== 'string') return
      const key = keyOf(file, s.$ref)
      if (!key || nodes.has(key)) return
      const [target, pointer] = key.split('#')
      const found = structuredClone(at(target, pointer))
      nodes.set(key, { file: target, node: found })
      take(target, found)
    })
  const rewrite = (file, node) =>
    walk(node, (s) => {
      if (typeof s.$ref !== 'string') return
      const key = keyOf(file, s.$ref)
      if (key) s.$ref = `#/components/schemas/${nameOf(key)}`
    })

  take('', spec)
  for (const [key, { file, node }] of nodes) {
    if (!key.split('#')[1]) for (const k of ['$schema', '$id', '$defs']) delete node[k]
    rewrite(file, node)
    dropValidationOnly(node)
    const alias = aliases.get(key)
    if (alias) {
      if (alias.description) node.description = alias.description
      node.required = [...new Set([...(node.required ?? []), ...alias.required])]
      if (Object.keys(alias.refined).length) Object.assign(node.properties, structuredClone(alias.refined))
    }
    schemas[nameOf(key)] = node
  }
  rewrite('', spec)

  // A component that is a published one with more required (LoggedMealItem: MealItem with id and food)
  // is written out whole, so its type isn't an intersection that leaves them possibly undefined.
  const byName = new Map([...nodes.keys()].map((key) => [nameOf(key), key]))
  for (const [name, node] of Object.entries(schemas)) {
    const base = node.allOf?.[0]?.$ref?.replace('#/components/schemas/', '')
    if (node.allOf?.length !== 2 || !isRequiredOnly(node.allOf[1]) || !byName.has(base)) continue
    const out = structuredClone(schemas[base])
    if (node.description) out.description = node.description
    out.required = [...new Set([...(out.required ?? []), ...node.allOf[1].required])]
    schemas[name] = out
  }
}
