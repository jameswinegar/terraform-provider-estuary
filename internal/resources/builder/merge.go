package builder

import (
	"context"
	"maps"
	"reflect"

	"github.com/estuary/terraform-provider-estuary/internal/catalog"
	"github.com/estuary/terraform-provider-estuary/internal/utils"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
	"github.com/hashicorp/terraform-plugin-log/tflog"
	"gopkg.in/yaml.v3"
)

// mergeLive merges the plan over the live spec, keeping live settings Terraform doesn't manage, unmanaged bindings,
// resource metadata, backfill counters and the encrypted endpoint when unchanged. The live publication ID goes with
// it, so the control plane rejects the publication when another one changed the entry since this read. It returns the
// resets and a copy of the live spec, nil when the entry doesn't exist.
func (entryResource *entryResource[D, S]) mergeLive(ctx context.Context, name string, catalogName string, document map[string]any, keepUnmanaged bool, recordsTriggers bool, plan tftypes.Value, prior tftypes.Value) ([]string, map[string]any, error) {
	live, err := entryResource.readSealed(ctx, catalogName)

	if err != nil || live == nil {
		return nil, nil, err
	}

	if pubID, found := live[catalog.ExpectPubIDKey]; found {
		document[catalog.ExpectPubIDKey] = pubID
	}

	original, err := utils.YAMLDocument(live)

	if err != nil {
		return nil, nil, err
	}

	priorDocument, err := entryResource.codec.Document(prior)

	if err != nil {
		return nil, nil, err
	}

	keepUnmanagedKeys(document, priorDocument, live)
	keepLiveFlags(document, live)
	keepSourceNaming(document, live)

	resets, err := entryResource.mergeLiveBindings(name, document, live, keepUnmanaged, recordsTriggers, plan, prior)

	if err == nil {
		err = entryResource.keepSealedEndpoint(ctx, catalogName, document, priorDocument, live, plan, prior)
	}

	if err != nil {
		return nil, nil, err
	}

	return resets, original, nil
}

// keepUnmanagedKeys copies the live keys the plan doesn't set and Terraform didn't manage.
func keepUnmanagedKeys(document map[string]any, priorDocument map[string]any, live map[string]any) {
	for key, value := range live {
		if _, planned := document[key]; !planned && priorDocument[key] == nil {
			document[key] = value
		}
	}
}

// keepLiveFlags copies the live shard flags the plan doesn't set, such as the runtime ones Estuary sets, which Terraform
// never removes.
func keepLiveFlags(document map[string]any, live map[string]any) {
	var liveFlags map[string]any = utils.Lookup(live, catalog.ShardsKey, catalog.ShardFlagsKey)

	if len(liveFlags) == 0 {
		return
	}

	shards, isShards := document[catalog.ShardsKey].(map[string]any)

	if !isShards {
		shards = map[string]any{}
		document[catalog.ShardsKey] = shards
	}

	if shards[catalog.ShardFlagsKey] == nil {
		shards[catalog.ShardFlagsKey] = map[string]any{}
	}

	flags, isFlags := shards[catalog.ShardFlagsKey].(map[string]any)

	if !isFlags {
		return
	}

	for flag, value := range liveFlags {
		if _, planned := flags[flag]; !planned {
			flags[flag] = value
		}
	}
}

// keepSourceNaming copies the deprecated source targetNaming, which has no attribute, while the plan keeps a source.
func keepSourceNaming(document map[string]any, live map[string]any) {
	naming, found := utils.Lookup(live, catalog.SourceKey)[catalog.SourceTargetNamingKey]
	source := utils.Lookup(document, catalog.SourceKey)

	if found && source != nil {
		source[catalog.SourceTargetNamingKey] = naming
	}
}

// publishesNothing reports whether publishing document leaves the live spec as the provider reads it: they're equal,
// or document only leaves out empty live values that no attribute tells from unset ones, such as a blank mode.
func (codec *Codec[D, S]) publishesNothing(document map[string]any, live map[string]any) (bool, error) {
	if reflect.DeepEqual(document, live) {
		return true, nil
	}

	spec, err := decode[S](liveDocument(live), false)

	if err != nil {
		return false, err
	}

	read, err := utils.YAMLDocument(spec)

	return err == nil && equalAsRead(document, live, read), err
}

// equalAsRead compares a document with a live one, taking a live value document leaves out as equal when it's empty
// and read, the live document converted through the spec types, leaves it out too.
func equalAsRead(document any, live any, read any) bool {
	switch typed := document.(type) {
	case map[string]any:
		liveObject, isObject := live.(map[string]any)
		readObject, _ := read.(map[string]any)

		if !isObject {
			return false
		}

		for key, value := range typed {
			if liveNested, found := liveObject[key]; !found || !equalAsRead(value, liveNested, readObject[key]) {
				return false
			}
		}

		for key, value := range liveObject {
			_, planned := typed[key]
			_, isRead := readObject[key]

			if !planned && (isRead || !emptyValue(value)) {
				return false
			}
		}

		return true
	case []any:
		liveItems, isList := live.([]any)
		readItems, _ := read.([]any)

		if !isList || len(typed) != len(liveItems) {
			return false
		}

		for index, item := range typed {
			var readItem any

			if index < len(readItems) {
				readItem = readItems[index]
			}

			if !equalAsRead(item, liveItems[index], readItem) {
				return false
			}
		}

		return true
	}

	return reflect.DeepEqual(document, live)
}

// emptyValue reports whether a YAML value is null, zero or an empty list or object.
func emptyValue(value any) bool {
	var reflected reflect.Value = reflect.ValueOf(value)

	switch reflected.Kind() {
	case reflect.Invalid:
		return true
	case reflect.Map, reflect.Slice:
		return reflected.Len() == 0
	default:
		return reflected.IsZero()
	}
}

// withoutFlags returns a copy of spec without shard flags, spec itself when it has none.
func withoutFlags(spec map[string]any) map[string]any {
	shards, isShards := spec[catalog.ShardsKey].(map[string]any)

	if _, hasFlags := shards[catalog.ShardFlagsKey]; !isShards || !hasFlags {
		return spec
	}

	var copied map[string]any = maps.Clone(spec)
	var kept map[string]any = maps.Clone(shards)

	delete(kept, catalog.ShardFlagsKey)

	copied[catalog.ShardsKey] = kept

	if len(kept) == 0 {
		delete(copied, catalog.ShardsKey)
	}

	return copied
}

// mergeLiveBindings sets the published bindings, see newPlannedPublication, with the live resource metadata and
// backfill counters, plus one for each backfill, none while recordsTriggers. Bindings pair as in the plan, through the
// Terraform value of the live spec. It returns the resets, failing on backfill mode changes and switches from delta to
// standard updates without a backfill.
func (entryResource *entryResource[D, S]) mergeLiveBindings(name string, document map[string]any, live map[string]any, keepUnmanaged bool, recordsTriggers bool, plan tftypes.Value, prior tftypes.Value) ([]string, error) {
	var current []any = catalog.Bindings(live)

	liveValue, _, err := entryResource.codec.liveValue(name, live)

	if err != nil {
		return nil, err
	}

	pairing, err := entryResource.catalogType.resourcePath.newPairing(plan, prior, func() (tftypes.Value, bool) { return liveValue, true })

	if err != nil {
		return nil, err
	}

	pairing.recordsTriggers = recordsTriggers

	publication, err := newPlannedPublication(catalog.Bindings(document), current, keepUnmanaged, pairing, entryResource.catalogType)

	if err == nil {
		err = missingBackfillsError(publication.missing)
	}

	if err != nil {
		return nil, err
	}

	keepResourceMetadata(publication.published, current)
	keepBackfills(publication.published, current, publication.backfills)

	if keepUnmanaged {
		document[catalog.BindingsKey] = documents(publication.published)
	}

	return publication.resets, nil
}

// keepSealedEndpoint publishes the sealed live endpoint while the plan changes neither the endpoint nor its secrets,
// so unchanged secrets aren't sent again. A live image other than the planned one, such as one changed outside
// Terraform while refreshes failed, is never kept.
func (entryResource *entryResource[D, S]) keepSealedEndpoint(ctx context.Context, catalogName string, document map[string]any, priorDocument map[string]any, live map[string]any, plan tftypes.Value, prior tftypes.Value) error {
	if entryResource.codec.secrets.changed(plan, prior) {
		tflog.Debug(ctx, "Publishing the planned endpoint, its secrets changed", map[string]any{"name": catalogName})

		return nil
	}

	plannedDocument, err := entryResource.codec.Document(plan)

	if err != nil {
		return err
	}

	if !reflect.DeepEqual(plannedDocument[catalog.EndpointKey], priorDocument[catalog.EndpointKey]) {
		tflog.Debug(ctx, "Publishing the planned endpoint, it changed", map[string]any{"name": catalogName, "planned": endpointYAML(plannedDocument), "prior": endpointYAML(priorDocument)})

		return nil
	}

	if catalog.ConnectorImage(live) != catalog.ConnectorImage(plannedDocument) {
		tflog.Debug(ctx, "Publishing the planned endpoint, the live image differs", map[string]any{"name": catalogName})

		return nil
	}

	tflog.Debug(ctx, "Keeping the sealed live endpoint", map[string]any{"name": catalogName})

	document[catalog.EndpointKey] = live[catalog.EndpointKey]

	return nil
}

// endpointYAML returns a document's endpoint as YAML for logs, safe since plans never hold write-only values.
func endpointYAML(document map[string]any) string {
	content, err := yaml.Marshal(document[catalog.EndpointKey])

	if err != nil {
		return err.Error()
	}

	return string(content)
}
