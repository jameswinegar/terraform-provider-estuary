package builder

import (
	"context"
	"reflect"
	"slices"
	"strings"

	"github.com/estuary/terraform-provider-estuary/internal/catalog"
	"github.com/estuary/terraform-provider-estuary/internal/resources/builder/translator"
	"github.com/hashicorp/terraform-plugin-framework/diag"
	"github.com/hashicorp/terraform-plugin-go/tftypes"
)

// planOmittedSecrets returns validateOmittedSecrets for a plan that publishes its endpoint: one that creates or
// replaces the entry, or changes its endpoint or secrets. It leaves values unknown at plan to the apply.
func (entryResource *entryResource[D, S]) planOmittedSecrets(ctx context.Context, plan tftypes.Value, config tftypes.Value, state tftypes.Value) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	var live map[string]any

	configured, err := entryResource.codec.secrets.withConfigSecrets(plan, config)

	if err == nil && !state.IsNull() {
		if !entryResource.replacesEntry(plan, state) && !entryResource.changesEndpoint(plan, state) {
			return diagnostics
		}

		name, _ := known[string](blockAttribute(state, nameAttribute, tftypes.String))

		live, err = entryResource.readSealed(ctx, entryResource.storedCatalogName(state, name))
	}

	if err != nil {
		diagnostics.AddError("Planning "+entryResource.catalogType.name+" secrets", err.Error())
		return diagnostics
	}

	return entryResource.validateOmittedSecrets(configured, state, live)
}

// changesEndpoint reports whether the plan changes the endpoint or its secrets, false while the plan can't be converted.
func (entryResource *entryResource[D, S]) changesEndpoint(plan tftypes.Value, state tftypes.Value) bool {
	if entryResource.codec.secrets.changed(plan, state) {
		return true
	}

	planned, err := entryResource.codec.Document(plan)

	if err != nil {
		return false
	}

	prior, err := entryResource.codec.Document(state)

	return err == nil && !reflect.DeepEqual(planned[catalog.EndpointKey], prior[catalog.EndpointKey])
}

// validateOmittedSecrets rejects publishing an endpoint without a secret the configuration leaves out: one the sealed
// live spec holds and Terraform never managed, as an import leaves it, or one a new block requires. Estuary only takes
// an encrypted value back along with the rest of the unchanged endpoint, so it can't be kept in a changed one.
func (entryResource *entryResource[D, S]) validateOmittedSecrets(configured tftypes.Value, state tftypes.Value, sealed map[string]any) diag.Diagnostics {
	var diagnostics diag.Diagnostics
	var live tftypes.Value

	if sealed != nil {
		spec, err := decode[S](catalog.WithSecretPlaceholders(sealed), false)

		if err == nil {
			live, err = entryResource.codec.Value("", spec)
		}

		if err != nil {
			diagnostics.AddError("Reading the secrets of the live "+entryResource.catalogType.name, err.Error())
			return diagnostics
		}
	}

	dropped, missing := entryResource.codec.secrets.omitted(configured, state, live)

	if len(dropped) > 0 {
		diagnostics.AddError(entryResource.warningSummary("Secrets missing from the configuration", configured),
			"Estuary holds these secrets, which the configuration doesn't set:\n\n- "+strings.Join(pathTexts(dropped), "\n- ")+"\n\n"+
				"They stay as they are while the endpoint and its other secrets don't change. This plan changes them, or replaces "+
				"the "+entryResource.catalogType.name+", so it would publish the endpoint without these secrets. Set them in the "+
				"same change, or undo it. To delete one on purpose, set it, apply, then remove it.")
	}

	// Without an attribute path, whose source Terraform would print.
	for _, secret := range missing {
		diagnostics.AddError(entryResource.warningSummary("Missing secret", configured), attributePath(secret).String()+" must be set, as Estuary doesn't hold it yet. Only an imported "+
			entryResource.catalogType.name+" whose live spec has it can leave it out.")
	}

	return diagnostics
}

// omitted returns the paths of the secrets config leaves out in the blocks it sets and state holds no hash for: those
// live holds, unless config switches their block to another variant, and those required to create an entry it doesn't.
func (secrets secrets) omitted(config tftypes.Value, state tftypes.Value, live tftypes.Value) ([]*tftypes.AttributePath, []*tftypes.AttributePath) {
	var dropped, missing []*tftypes.AttributePath

	_ = tftypes.Walk(config, func(path *tftypes.AttributePath, current tftypes.Value) (bool, error) {
		if !current.IsNull() || !secrets.writeOnly(path) {
			return true, nil
		}

		if hash, err := attributeValue(state, hashPath(path)); err == nil && !hash.IsNull() {
			return true, nil
		}

		held, err := attributeValue(live, path)
		text, _ := known[string](held)

		if err != nil || text == "" {
			if attribute, err := secrets.schema.AttributeAtTerraformPath(context.Background(), path); err == nil && translator.RequiredOnCreate(attribute) {
				missing = append(missing, path)
			}
		} else if !secrets.switchesVariant(config, live, path) {
			dropped = append(dropped, path)
		}

		return true, nil
	})

	return dropped, missing
}

// hashPath returns the path of the hash of the secret at path.
func hashPath(path *tftypes.AttributePath) *tftypes.AttributePath {
	var steps []tftypes.AttributePathStep = slices.Clone(path.Steps())
	name, _ := steps[len(steps)-1].(tftypes.AttributeName)

	steps[len(steps)-1] = name + tftypes.AttributeName(translator.HashSuffix)

	return tftypes.NewAttributePathWithSteps(steps)
}

// switchesVariant reports whether config selects another variant than live, such as another auth_type, in a block
// holding the secret at path, or adds a block with variants beside it, such as the credentials replacing a password.
func (secrets secrets) switchesVariant(config tftypes.Value, live tftypes.Value, path *tftypes.AttributePath) bool {
	var steps []tftypes.AttributePathStep = path.Steps()

	for depth := len(steps) - 1; depth > 0; depth-- {
		var block *tftypes.AttributePath = tftypes.NewAttributePathWithSteps(steps[:depth])
		configured, isBlock := secrets.variants(config, block)

		if held, _ := secrets.variants(live, block); isBlock && !reflect.DeepEqual(configured, held) {
			return true
		}
	}

	var parent *tftypes.AttributePath = path.WithoutLastStep()
	var siblings map[string]tftypes.Value

	block, err := attributeValue(config, parent)

	if err != nil || block.As(&siblings) != nil {
		return false
	}

	for name, sibling := range siblings {
		held, err := attributeValue(live, parent.WithAttributeName(name))
		added, _ := secrets.variants(config, parent.WithAttributeName(name))

		if !sibling.IsNull() && (err != nil || held.IsNull()) && len(added) > 0 {
			return true
		}
	}

	return false
}

// variants returns the text of each attribute selecting a variant of the block at path, see translator.SelectsVariant,
// reporting false when value has no such block.
func (secrets secrets) variants(value tftypes.Value, path *tftypes.AttributePath) (map[string]string, bool) {
	var attributes map[string]tftypes.Value
	var variants map[string]string = map[string]string{}

	block, err := attributeValue(value, path)

	if err != nil || !block.IsKnown() || block.IsNull() || block.As(&attributes) != nil {
		return variants, false
	}

	for name, current := range attributes {
		attribute, err := secrets.schema.AttributeAtTerraformPath(context.Background(), path.WithAttributeName(name))

		if err == nil && translator.SelectsVariant(attribute) {
			variants[name], _ = known[string](current)
		}
	}

	return variants, true
}

// pathTexts returns paths as configurations write them.
func pathTexts(paths []*tftypes.AttributePath) []string {
	var texts []string = make([]string, len(paths))

	for index, path := range paths {
		texts[index] = attributePath(path).String()
	}

	return texts
}
