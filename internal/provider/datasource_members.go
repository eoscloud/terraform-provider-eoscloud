package provider

import (
	"context"
	"net/url"

	"github.com/hashicorp/terraform-plugin-framework/datasource"
	"github.com/hashicorp/terraform-plugin-framework/datasource/schema"
	"github.com/hashicorp/terraform-plugin-framework/types"
	"go.eoscloud.io/terraform-provider-eoscloud/internal/sdk"
)

var _ datasource.DataSource = &membersDataSource{}

// membersDataSource lists members assigned to an organization or realm.
// assignment_type defaults to "organization" when unset.
type membersDataSource struct {
	client sdk.Client
}

type memberDataModel struct {
	ID             types.String `tfsdk:"id"`
	AssignmentID   types.String `tfsdk:"assignment_id"`
	AssignmentType types.String `tfsdk:"assignment_type"`
	IdentityID     types.String `tfsdk:"identity_id"`
	Roles          types.List   `tfsdk:"roles"`
	Email          types.String `tfsdk:"email"`
	Firstname      types.String `tfsdk:"firstname"`
	Lastname       types.String `tfsdk:"lastname"`
}

type membersDataSourceModel struct {
	AssignmentID   types.String      `tfsdk:"assignment_id"`
	AssignmentType types.String      `tfsdk:"assignment_type"`
	Members        []memberDataModel `tfsdk:"members"`
}

func NewMembersDataSource() datasource.DataSource {
	return &membersDataSource{}
}

func (d *membersDataSource) Metadata(_ context.Context, req datasource.MetadataRequest, resp *datasource.MetadataResponse) {
	resp.TypeName = req.ProviderTypeName + "_members"
}

func (d *membersDataSource) Schema(_ context.Context, _ datasource.SchemaRequest, resp *datasource.SchemaResponse) {
	resp.Schema = schema.Schema{
		Description: "Lists members assigned to an eos cloud organization or realm.",
		Attributes: map[string]schema.Attribute{
			"assignment_id": schema.StringAttribute{
				Required:    true,
				Description: "ID of the organization or realm to list members for.",
			},
			"assignment_type": schema.StringAttribute{
				Optional:    true,
				Computed:    true,
				Description: "Type of the assignment target: \"organization\" or \"realm\". Defaults to \"organization\".",
			},
			"members": schema.ListNestedAttribute{
				Computed: true,
				NestedObject: schema.NestedAttributeObject{
					Attributes: map[string]schema.Attribute{
						"id":              schema.StringAttribute{Computed: true},
						"assignment_id":   schema.StringAttribute{Computed: true},
						"assignment_type": schema.StringAttribute{Computed: true},
						"identity_id":     schema.StringAttribute{Computed: true},
						"roles":           schema.ListAttribute{Computed: true, ElementType: types.StringType},
						"email":           schema.StringAttribute{Computed: true},
						"firstname":       schema.StringAttribute{Computed: true},
						"lastname":        schema.StringAttribute{Computed: true},
					},
				},
			},
		},
	}
}

func (d *membersDataSource) Configure(_ context.Context, req datasource.ConfigureRequest, resp *datasource.ConfigureResponse) {
	if req.ProviderData == nil {
		return
	}
	client, ok := req.ProviderData.(sdk.Client)
	if !ok {
		resp.Diagnostics.AddError("Unexpected Provider Data", "Expected sdk.Client")
		return
	}
	d.client = client
}

//nolint:gocognit // existing complexity, also flagged by SonarQube (go:S3776); refactor separately
func (d *membersDataSource) Read(ctx context.Context, req datasource.ReadRequest, resp *datasource.ReadResponse) {
	var config membersDataSourceModel
	resp.Diagnostics.Append(req.Config.Get(ctx, &config)...)
	if resp.Diagnostics.HasError() {
		return
	}

	assignmentType := "organization"
	if !config.AssignmentType.IsNull() && !config.AssignmentType.IsUnknown() && config.AssignmentType.ValueString() != "" {
		assignmentType = config.AssignmentType.ValueString()
	}

	filter := url.Values{
		"assignment_id":   []string{config.AssignmentID.ValueString()},
		"assignment_type": []string{assignmentType},
	}

	page, err := d.client.Member().List(ctx, filter)
	if err != nil {
		resp.Diagnostics.AddError("Error listing members", err.Error())
		return
	}

	state := membersDataSourceModel{
		AssignmentID:   config.AssignmentID,
		AssignmentType: types.StringValue(assignmentType),
	}

	if page != nil {
		for _, mbr := range page.Results {
			roles, diags := stringsToList(ctx, mbr.Roles)
			resp.Diagnostics.Append(diags...)

			m := memberDataModel{
				ID:             types.StringValue(mbr.ID),
				AssignmentID:   types.StringValue(mbr.AssignmentID),
				AssignmentType: types.StringValue(mbr.AssignmentType),
				IdentityID:     types.StringValue(mbr.IdentityID),
				Roles:          roles,
			}
			if mbr.Email != nil {
				m.Email = types.StringValue(*mbr.Email)
			} else {
				m.Email = types.StringNull()
			}
			if mbr.Firstname != nil {
				m.Firstname = types.StringValue(*mbr.Firstname)
			} else {
				m.Firstname = types.StringNull()
			}
			if mbr.Lastname != nil {
				m.Lastname = types.StringValue(*mbr.Lastname)
			} else {
				m.Lastname = types.StringNull()
			}
			state.Members = append(state.Members, m)
		}
	}
	if state.Members == nil {
		state.Members = []memberDataModel{}
	}

	resp.Diagnostics.Append(resp.State.Set(ctx, &state)...)
}
