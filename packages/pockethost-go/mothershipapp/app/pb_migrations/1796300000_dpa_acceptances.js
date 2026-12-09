/// <reference path="../pb_data/types.d.ts" />
// Click-to-accept for the Data Processing Agreement (/dpa). One row per acceptance: who accepted (user), which DPA
// version, the signer's name and title, the customer's legal name, address, country and GDPR role (SCC Annex I.A),
// and the account email, IP and user agent the request came from (set by the Go hook registerDPAHooks, never by the
// client). Rows are a signature record: users can read their own and create them, and
// nobody but a superuser can change or delete them.
migrate(
  (app) => {
    const base = { hidden: false, presentable: false, system: false }
    const text = (id, name, extra = {}) => ({
      ...base,
      autogeneratePattern: '',
      id,
      max: 0,
      min: 0,
      name,
      pattern: '',
      primaryKey: false,
      required: false,
      type: 'text',
      ...extra,
    })

    app.save(
      new Collection({
        id: 'pbc_dpaaccept01',
        name: 'dpa_acceptances',
        type: 'base',
        system: false,
        fields: [
          {
            autogeneratePattern: '[a-z0-9]{15}',
            hidden: false,
            id: 'text3208210256',
            max: 15,
            min: 15,
            name: 'id',
            pattern: '^[a-z0-9]+$',
            presentable: false,
            primaryKey: true,
            required: true,
            system: true,
            type: 'text',
          },
          {
            ...base,
            cascadeDelete: true,
            collectionId: 'systemprofiles0',
            id: 'dpauser1',
            maxSelect: 1,
            minSelect: 0,
            name: 'user',
            required: true,
            type: 'relation',
          },
          text('dpaversn', 'version', { required: true, min: 1, max: 20 }),
          text('dpaname1', 'name', { required: true, presentable: true, min: 1, max: 200 }),
          text('dpatitle', 'title', { max: 200 }),
          text('dpalegal', 'legal_name', { required: true, min: 1, max: 300 }),
          text('dpaaddr1', 'address', { required: true, min: 1, max: 500 }),
          text('dpacntry', 'country', { required: true, min: 1, max: 100 }),
          {
            ...base,
            id: 'dparole1',
            maxSelect: 1,
            name: 'role',
            required: true,
            type: 'select',
            values: ['controller', 'processor'],
          },
          text('dpaemail', 'email', { max: 255 }),
          text('dpaip001', 'ip', { max: 64 }),
          text('dpaua001', 'user_agent', { max: 500 }),
          {
            ...base,
            id: 'autodate2990389176',
            name: 'created',
            onCreate: true,
            onUpdate: false,
            type: 'autodate',
          },
        ],
        indexes: ['CREATE INDEX `idx_dpa_acceptances_user` ON `dpa_acceptances` (`user`)'],
        listRule: 'user = @request.auth.id',
        viewRule: 'user = @request.auth.id',
        createRule: '@request.auth.id != "" && @request.auth.collectionName = "users"',
        updateRule: null,
        deleteRule: null,
      })
    )
  },
  (app) => {
    app.delete(app.findCollectionByNameOrId('pbc_dpaaccept01'))
  }
)
