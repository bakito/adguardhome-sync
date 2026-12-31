package sync

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/google/go-cmp/cmp"
	"github.com/google/uuid"
	gm "go.uber.org/mock/gomock"

	"github.com/bakito/adguardhome-sync/internal/client"
	"github.com/bakito/adguardhome-sync/internal/client/model"
	clientmock "github.com/bakito/adguardhome-sync/internal/mocks/client"
	"github.com/bakito/adguardhome-sync/internal/types"
	"github.com/bakito/adguardhome-sync/internal/versions"
)

type testEnv struct {
	mockCtrl *gm.Controller
	cl       *clientmock.MockClient
	w        *worker
	ac       *actionContext
	te       error
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	mockCtrl := gm.NewController(t)
	cl := clientmock.NewMockClient(mockCtrl)
	te := errors.New(uuid.NewString())
	w := &worker{
		createClient: func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
			return cl, nil
		},
		cfg: &types.Config{
			Features: types.Features{
				DHCP: types.DHCP{
					ServerConfig: true,
					StaticLeases: true,
				},
				DNS: types.DNS{
					ServerConfig: true,
					Rewrites:     true,
					AccessLists:  true,
				},
				Filters: types.FiltersType{
					Blacklist: true,
					Whitelist: true,
					UserRules: true,
				},
				ClientSettings:  true,
				Services:        true,
				GeneralSettings: true,
				StatsConfig:     true,
				QueryLogConfig:  true,
				Theme:           true,
			},
			Replicas: []types.Replica{
				{},
			},
		},
	}

	ac := &actionContext{
		cfg: w.cfg,
		rl:  l,
		origin: &origin{
			profileInfo: &model.ProfileInfo{
				Name:     "origin",
				Language: "en",
				Theme:    "auto",
			},
			status:          &model.ServerStatus{},
			safeSearch:      &model.SafeSearchConfig{},
			queryLogConfig:  &model.GetQueryLogConfigResponse{},
			statsConfig:     &model.PutStatsConfigUpdateRequest{},
			rewriteSettings: &model.RewriteSettings{},
		},
		replicaStatus: &model.ServerStatus{},
		client:        cl,
		replica:       w.cfg.Replicas[0],
	}
	return &testEnv{
		mockCtrl: mockCtrl,
		cl:       cl,
		w:        w,
		ac:       ac,
		te:       te,
	}
}

func TestGetMetricsQueryLog(t *testing.T) {
	env := newTestEnv(t)
	env.w.cfg.API.Metrics.QueryLogLimit = 25
	inst := types.AdGuardInstance{Host: "example"}
	status := &model.ServerStatus{Running: true}
	stats := &model.Stats{NumDnsQueries: new(100)}
	log := &model.QueryLog{Data: &[]model.QueryLogItem{{Question: &model.DnsQuestion{Type: new("A")}}}}
	env.cl.EXPECT().Status().Return(status, nil).Times(2)
	env.cl.EXPECT().Stats().Return(stats, nil).Times(2)
	env.cl.EXPECT().QueryLog(25).Return(log, nil)
	env.cl.EXPECT().QueryLog(25).Return(log, env.te)

	got := env.w.getMetrics(inst)
	if got.HostName != inst.Host || got.QueryLog != log || got.Status != status || got.Stats != stats {
		t.Errorf("expected a complete sample, got %+v", got)
	}
	got = env.w.getMetrics(inst)
	if got.HostName != inst.Host || got.QueryLog != nil || got.Status != status || got.Stats != stats {
		t.Errorf("expected only the failed query log to be discarded, got %+v", got)
	}
}

func TestWorkerSkipsOverlappingSyncs(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		env := newTestEnv(t)
		env.w.cfg.Origin = &types.AdGuardInstance{}
		release := make(chan struct{})
		var attempts atomic.Int32
		env.w.createClient = func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
			attempts.Add(1)
			<-release
			return nil, env.te
		}

		go env.w.sync()
		go env.w.sync()
		synctest.Wait()
		if got := attempts.Load(); got != 1 {
			t.Errorf("started %d overlapping syncs, want 1", got)
		}

		close(release)
		synctest.Wait()
		env.w.sync()
		if got := attempts.Load(); got != 2 {
			t.Errorf("started %d syncs after retry, want 2", got)
		}
	})
}

func TestWorkerStatusWhenSyncFinishesDuringProbe(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		env := newTestEnv(t)
		env.w.cfg.Origin = &types.AdGuardInstance{WebHost: "origin"}
		env.w.cfg.Replicas = []types.Replica{{WebHost: "a"}, {WebHost: "b"}}

		// Hold the sync at the origin until the last replica is being probed.
		release := make(chan struct{})
		env.cl.EXPECT().Host().Return("origin")
		gm.InOrder(
			env.cl.EXPECT().Status().Do(func() { <-release }).Return(nil, env.te),
			env.cl.EXPECT().Status().Return(&model.ServerStatus{}, nil),
			env.cl.EXPECT().Status().Return(nil, env.te),
			env.cl.EXPECT().Status().Do(func() {
				close(release)
				synctest.Wait()
			}).Return(&model.ServerStatus{}, nil),
		)

		go env.w.sync()
		synctest.Wait()
		s := env.w.status()
		if len(s.Replicas) != 2 {
			t.Fatalf("got %d replicas, want 2", len(s.Replicas))
		}
		if s.SyncRunning || s.Replicas[0].Status != StatusDanger || s.Replicas[1].Status != StatusSuccess {
			t.Errorf("expected an idle worker with a failed first replica and healthy second replica, got %+v", s)
		}
	})
}

func TestSync(t *testing.T) {
	t.Run("worker", func(t *testing.T) {
		t.Run("actionRewriteSettings", func(t *testing.T) {
			rsO := model.RewriteSettings{Enabled: true}
			rsR := model.RewriteSettings{Enabled: false}

			t.Run("should update the rewrite settings", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.rewriteSettings = &rsO
				env.cl.EXPECT().RewriteSettings().Return(&rsR, nil)
				env.cl.EXPECT().SetRewriteSettings(&rsO).Return(nil)
				err := actionRewriteSettings(env.ac)
				if err != nil {
					t.Errorf("actionRewriteSettings() error = %v, want nil", err)
				}
			})
			t.Run("should not update the rewrite settings", func(t *testing.T) {
				rsR := model.RewriteSettings{Enabled: true}
				env := newTestEnv(t)
				env.ac.origin.rewriteSettings = &rsO
				env.cl.EXPECT().RewriteSettings().Return(&rsR, nil)
				err := actionRewriteSettings(env.ac)
				if err != nil {
					t.Errorf("actionRewriteSettings() error = %v, want nil", err)
				}
			})
		})
		t.Run("actionRewriteEntries", func(t *testing.T) {
			domain := uuid.NewString()
			answer := uuid.NewString()
			reO := model.RewriteEntries{{Domain: &domain, Answer: &answer}}
			reR := model.RewriteEntries{{Domain: &domain, Answer: &answer}}

			t.Run("should have no changes (empty slices)", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.rewriteEntries = &reO
				env.cl.EXPECT().RewriteEntries().Return(&reR, nil)
				env.cl.EXPECT().AddRewriteEntries()
				env.cl.EXPECT().DeleteRewriteEntries()
				env.cl.EXPECT().UpdateRewriteEntries()
				err := actionRewriteEntries(env.ac)
				if err != nil {
					t.Errorf("actionRewriteEntries() error = %v, want nil", err)
				}
			})
			t.Run("should add one rewrite entry", func(t *testing.T) {
				env := newTestEnv(t)
				reRLocal := model.RewriteEntries{}
				env.ac.origin.rewriteEntries = &reO
				env.cl.EXPECT().RewriteEntries().Return(&reRLocal, nil)
				env.cl.EXPECT().AddRewriteEntries(reO[0])
				env.cl.EXPECT().DeleteRewriteEntries()
				env.cl.EXPECT().UpdateRewriteEntries()
				err := actionRewriteEntries(env.ac)
				if err != nil {
					t.Errorf("actionRewriteEntries() error = %v, want nil", err)
				}
			})
			t.Run("should remove one rewrite entry", func(t *testing.T) {
				env := newTestEnv(t)
				reOLocal := model.RewriteEntries{}
				env.ac.origin.rewriteEntries = &reOLocal
				env.cl.EXPECT().RewriteEntries().Return(&reR, nil)
				env.cl.EXPECT().AddRewriteEntries()
				env.cl.EXPECT().DeleteRewriteEntries(reR[0])
				env.cl.EXPECT().UpdateRewriteEntries()
				err := actionRewriteEntries(env.ac)
				if err != nil {
					t.Errorf("actionRewriteEntries() error = %v, want nil", err)
				}
			})
			t.Run("should update one rewrite entry", func(t *testing.T) {
				env := newTestEnv(t)
				reOLocal := model.RewriteEntries{{Domain: &domain, Answer: &answer, Enabled: new(false)}}
				reRLocal := model.RewriteEntries{{Domain: &domain, Answer: &answer, Enabled: new(true)}}
				env.ac.origin.rewriteEntries = &reOLocal
				env.cl.EXPECT().RewriteEntries().Return(&reRLocal, nil)
				env.cl.EXPECT().AddRewriteEntries()
				env.cl.EXPECT().DeleteRewriteEntries()
				env.cl.EXPECT().UpdateRewriteEntries(gm.Any())
				err := actionRewriteEntries(env.ac)
				if err != nil {
					t.Errorf("actionRewriteEntries() error = %v, want nil", err)
				}
			})
			t.Run("should delete duplicates before restoring the first source entry", func(t *testing.T) {
				env := newTestEnv(t)
				enabled := model.RewriteEntry{Domain: &domain, Answer: &answer, Enabled: new(true)}
				disabled := enabled
				disabled.Enabled = new(false)
				other := enabled
				other.Answer = new("192.0.2.2")
				replica := model.RewriteEntries{enabled, other, enabled, enabled}
				env.ac.origin.rewriteEntries = &model.RewriteEntries{other, disabled, enabled}
				gm.InOrder(
					env.cl.EXPECT().RewriteEntries().Return(&replica, nil),
					env.cl.EXPECT().DeleteRewriteEntries(model.RewriteEntries{enabled}),
					env.cl.EXPECT().AddRewriteEntries(model.RewriteEntries{disabled}),
					env.cl.EXPECT().UpdateRewriteEntries(),
				)
				if err := actionRewriteEntries(env.ac); err != nil {
					t.Fatal(err)
				}
			})
			t.Run("should return error when error on RewriteEntries()", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.rewriteEntries = &reO
				env.cl.EXPECT().RewriteEntries().Return(nil, env.te)
				err := actionRewriteEntries(env.ac)
				if err == nil {
					t.Error("actionRewriteEntries() error = nil, want error")
				}
			})
			t.Run("should return error when error on AddRewriteEntries()", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.rewriteEntries = &reO
				env.cl.EXPECT().RewriteEntries().Return(&reR, nil)
				env.cl.EXPECT().DeleteRewriteEntries()
				env.cl.EXPECT().AddRewriteEntries().Return(env.te)
				err := actionRewriteEntries(env.ac)
				if err == nil {
					t.Error("actionRewriteEntries() error = nil, want error")
				}
			})
			t.Run("should return error when error on DeleteRewriteEntries()", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.rewriteEntries = &reO
				env.cl.EXPECT().RewriteEntries().Return(&reR, nil)
				env.cl.EXPECT().DeleteRewriteEntries().Return(env.te)
				err := actionRewriteEntries(env.ac)
				if err == nil {
					t.Error("actionRewriteEntries() error = nil, want error")
				}
			})
		})

		t.Run("actionClientSettings", func(t *testing.T) {
			name := uuid.NewString()

			t.Run("should have no changes (empty slices)", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.clients = &model.Clients{Clients: &model.ClientsArray{{Name: &name}}}
				clR := &model.Clients{Clients: &model.ClientsArray{{Name: &name}}}
				env.cl.EXPECT().Clients().Return(clR, nil)
				err := actionClientSettings(env.ac)
				if err != nil {
					t.Errorf("actionClientSettings() error = %v, want nil", err)
				}
			})
			t.Run("should add one client", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.clients = &model.Clients{Clients: &model.ClientsArray{{Name: &name}}}
				clRLocal := &model.Clients{Clients: &model.ClientsArray{}}
				env.cl.EXPECT().Clients().Return(clRLocal, nil)
				env.cl.EXPECT().AddClient(&(*env.ac.origin.clients.Clients)[0])
				err := actionClientSettings(env.ac)
				if err != nil {
					t.Errorf("actionClientSettings() error = %v, want nil", err)
				}
			})
			t.Run("should update one client", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.clients = &model.Clients{Clients: &model.ClientsArray{{Name: &name}}}
				clRLocal := &model.Clients{Clients: &model.ClientsArray{{Name: &name, FilteringEnabled: new(true)}}}
				env.cl.EXPECT().Clients().Return(clRLocal, nil)
				env.cl.EXPECT().UpdateClient(&(*env.ac.origin.clients.Clients)[0])
				err := actionClientSettings(env.ac)
				if err != nil {
					t.Errorf("actionClientSettings() error = %v, want nil", err)
				}
			})
			t.Run("should delete one client", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.clients = &model.Clients{Clients: &model.ClientsArray{}}
				clR := &model.Clients{Clients: &model.ClientsArray{{Name: &name}}}
				env.cl.EXPECT().Clients().Return(clR, nil)
				env.cl.EXPECT().DeleteClient(&(*clR.Clients)[0])
				err := actionClientSettings(env.ac)
				if err != nil {
					t.Errorf("actionClientSettings() error = %v, want nil", err)
				}
			})
			t.Run("should release client IDs before reusing them", func(t *testing.T) {
				env := newTestEnv(t)
				retired := model.Client{Name: new("desktop"), Ids: &[]string{"192.0.2.11"}}
				laptop := model.Client{Name: new("laptop"), Ids: &[]string{"192.0.2.10"}}
				moved := model.Client{Name: laptop.Name, Ids: retired.Ids}
				printer := model.Client{Name: new("printer"), Ids: laptop.Ids}

				replica := &model.Clients{Clients: &model.ClientsArray{retired, laptop}}
				env.ac.origin.clients = &model.Clients{Clients: &model.ClientsArray{moved, printer}}
				env.cl.EXPECT().Clients().Return(replica, nil)
				gm.InOrder(
					env.cl.EXPECT().DeleteClient(&retired),
					env.cl.EXPECT().UpdateClient(&moved),
					env.cl.EXPECT().AddClient(&printer),
				)
				if err := actionClientSettings(env.ac); err != nil {
					t.Errorf("actionClientSettings() error = %v, want nil", err)
				}
			})
			t.Run("should return error when error on Clients()", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Clients().Return(nil, env.te)
				err := actionClientSettings(env.ac)
				if err == nil {
					t.Error("actionClientSettings() error = nil, want error")
				}
			})
		})

		t.Run("actionParental", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Parental()
				err := actionParental(env.ac)
				if err != nil {
					t.Errorf("actionParental() error = %v, want nil", err)
				}
			})
			t.Run("should have parental enabled changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.parental = true
				env.cl.EXPECT().Parental()
				env.cl.EXPECT().ToggleParental(true)
				err := actionParental(env.ac)
				if err != nil {
					t.Errorf("actionParental() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionProtection", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				err := actionProtection(env.ac)
				if err != nil {
					t.Errorf("actionProtection() error = %v, want nil", err)
				}
			})
			t.Run("should have protection enabled changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.status.ProtectionEnabled = true
				env.cl.EXPECT().ToggleProtection(true)
				err := actionProtection(env.ac)
				if err != nil {
					t.Errorf("actionProtection() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionSafeSearchConfig", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().SafeSearchConfig().Return(env.ac.origin.safeSearch, nil)

				err := actionSafeSearchConfig(env.ac)
				if err != nil {
					t.Errorf("actionSafeSearchConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have safeSearch enabled changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.safeSearch = &model.SafeSearchConfig{Enabled: new(true)}
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				env.cl.EXPECT().SetSafeSearchConfig(env.ac.origin.safeSearch)
				err := actionSafeSearchConfig(env.ac)
				if err != nil {
					t.Errorf("actionSafeSearchConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have Duckduckgo safeSearch enabled changed", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.safeSearch = &model.SafeSearchConfig{Duckduckgo: new(true)}
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{Google: new(true)}, nil)
				env.cl.EXPECT().SetSafeSearchConfig(env.ac.origin.safeSearch)
				err := actionSafeSearchConfig(env.ac)
				if err != nil {
					t.Errorf("actionSafeSearchConfig() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionProfileInfo", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().ProfileInfo().Return(env.ac.origin.profileInfo, nil)
				err := actionProfileInfo(env.ac)
				if err != nil {
					t.Errorf("actionProfileInfo() error = %v, want nil", err)
				}
			})
			t.Run("should have profileInfo language changed", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.profileInfo.Language = "de"
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{Name: "replica", Language: "en"}, nil)
				env.cl.EXPECT().SetProfileInfo(&model.ProfileInfo{
					Language: "de",
					Name:     "replica",
					Theme:    "auto",
				})
				err := actionProfileInfo(env.ac)
				if err != nil {
					t.Errorf("actionProfileInfo() error = %v, want nil", err)
				}
			})
			t.Run("should not change theme if feature is disabled", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.profileInfo.Language = "de"
				env.ac.cfg.Features.Theme = false
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{Name: "replica", Language: "en"}, nil)
				env.cl.EXPECT().SetProfileInfo(&model.ProfileInfo{
					Language: "de",
					Name:     "replica",
					Theme:    "",
				})
				err := actionProfileInfo(env.ac)
				if err != nil {
					t.Errorf("actionProfileInfo() error = %v, want nil", err)
				}
			})
			t.Run("should not sync profileInfo if language is not set", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.profileInfo.Language = ""
				env.cl.EXPECT().
					ProfileInfo().
					Return(&model.ProfileInfo{Name: "replica", Language: "en", Theme: "auto"}, nil)
				env.cl.EXPECT().SetProfileInfo(env.ac.origin.profileInfo).Times(0)
				err := actionProfileInfo(env.ac)
				if err != nil {
					t.Errorf("actionProfileInfo() error = %v, want nil", err)
				}
			})
			t.Run("should not sync profileInfo if theme is not set", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.profileInfo.Theme = ""
				env.cl.EXPECT().
					ProfileInfo().
					Return(&model.ProfileInfo{Name: "replica", Language: "en", Theme: "auto"}, nil)
				env.cl.EXPECT().SetProfileInfo(env.ac.origin.profileInfo).Times(0)
				err := actionProfileInfo(env.ac)
				if err != nil {
					t.Errorf("actionProfileInfo() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionSafeBrowsing", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().SafeBrowsing()
				err := actionSafeBrowsing(env.ac)
				if err != nil {
					t.Errorf("actionSafeBrowsing() error = %v, want nil", err)
				}
			})

			t.Run("should have safeBrowsing enabled changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.safeBrowsing = true
				env.cl.EXPECT().SafeBrowsing()
				env.cl.EXPECT().ToggleSafeBrowsing(true)
				err := actionSafeBrowsing(env.ac)
				if err != nil {
					t.Errorf("actionSafeBrowsing() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionQueryLogConfig", func(t *testing.T) {
			qlc := &model.GetQueryLogConfigResponse{}
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().QueryLogConfig().Return(qlc, nil)
				err := actionQueryLogConfig(env.ac)
				if err != nil {
					t.Errorf("actionQueryLogConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have QueryLogConfig changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.queryLogConfig.Interval = 123
				env.cl.EXPECT().QueryLogConfig().Return(qlc, nil)
				env.cl.EXPECT().
					SetQueryLogConfig(&model.GetQueryLogConfigResponse{Interval: 123})
				err := actionQueryLogConfig(env.ac)
				if err != nil {
					t.Errorf("actionQueryLogConfig() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionStatsConfig", func(t *testing.T) {
			sc := &model.PutStatsConfigUpdateRequest{}
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().StatsConfig().Return(sc, nil)
				err := actionStatsConfig(env.ac)
				if err != nil {
					t.Errorf("actionStatsConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have StatsConfig changes", func(t *testing.T) {
				env := newTestEnv(t)
				var interval float32 = 123
				env.ac.origin.statsConfig.Interval = interval
				env.cl.EXPECT().StatsConfig().Return(sc, nil)
				env.cl.EXPECT().SetStatsConfig(&model.PutStatsConfigUpdateRequest{Interval: interval})
				err := actionStatsConfig(env.ac)
				if err != nil {
					t.Errorf("actionStatsConfig() error = %v, want nil", err)
				}
			})
		})

		t.Run("statusWithSetup", func(t *testing.T) {
			status := &model.ServerStatus{}
			inst := types.Replica{
				AutoSetup: true,
			}
			t.Run("should get the replica status", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Status().Return(status, nil)
				st, err := env.w.statusWithSetup(l, inst, env.cl)
				if err != nil {
					t.Errorf("statusWithSetup() error = %v, want nil", err)
				}
				if diff := cmp.Diff(status, st); diff != "" {
					t.Errorf("statusWithSetup() mismatch (-want +got):\n%s", diff)
				}
			})
			t.Run("should runs setup before getting replica status", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Status().Return(nil, client.ErrSetupNeeded)
				env.cl.EXPECT().Setup()
				env.cl.EXPECT().Status().Return(status, nil)
				st, err := env.w.statusWithSetup(l, inst, env.cl)
				if err != nil {
					t.Errorf("statusWithSetup() error = %v, want nil", err)
				}
				if diff := cmp.Diff(status, st); diff != "" {
					t.Errorf("statusWithSetup() mismatch (-want +got):\n%s", diff)
				}
			})
			t.Run("should fail on setup", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Status().Return(nil, client.ErrSetupNeeded)
				env.cl.EXPECT().Setup().Return(env.te)
				st, err := env.w.statusWithSetup(l, inst, env.cl)
				if !errors.Is(err, env.te) {
					t.Errorf("statusWithSetup() error = %v, want %v", err, env.te)
				}
				if st != nil {
					t.Errorf("statusWithSetup() st = %v, want nil", st)
				}
			})
		})

		t.Run("actionBlockedServicesSchedule", func(t *testing.T) {
			rbss := &model.BlockedServicesSchedule{}
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.blockedServicesSchedule = &model.BlockedServicesSchedule{}
				env.cl.EXPECT().BlockedServicesSchedule().Return(env.ac.origin.blockedServicesSchedule, nil)
				err := actionBlockedServicesSchedule(env.ac)
				if err != nil {
					t.Errorf("actionBlockedServicesSchedule() error = %v, want nil", err)
				}
			})
			t.Run("should have blockedServices schedule changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.blockedServicesSchedule = &model.BlockedServicesSchedule{Ids: new([]string{"bar"})}

				env.cl.EXPECT().BlockedServicesSchedule().Return(rbss, nil)
				env.cl.EXPECT().SetBlockedServicesSchedule(env.ac.origin.blockedServicesSchedule)
				err := actionBlockedServicesSchedule(env.ac)
				if err != nil {
					t.Errorf("actionBlockedServicesSchedule() error = %v, want nil", err)
				}
			})
			// The origin answers its ids in its own order and a replica holds them
			// sorted: the first replica of every run was written again (#1014).
			t.Run("should have no changes when only the order of the ids differs", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.blockedServicesSchedule = &model.BlockedServicesSchedule{
					Ids: new([]string{"youtube", "discord", "tiktok"}),
				}
				replica := &model.BlockedServicesSchedule{Ids: new([]string{"discord", "tiktok", "youtube"})}
				env.cl.EXPECT().BlockedServicesSchedule().Return(replica, nil)
				err := actionBlockedServicesSchedule(env.ac)
				if err != nil {
					t.Errorf("actionBlockedServicesSchedule() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionFilters", func(t *testing.T) {
			rf := &model.FilterStatus{}
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				env.cl.EXPECT().Filtering().Return(rf, nil)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should have changes user rules", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.UserRules = new([]string{"foo"})
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().SetCustomRules(env.ac.origin.filters.UserRules)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should sync a rule moved out of a comment", func(t *testing.T) {
				env := newTestEnv(t)
				rules := new([]string{"! comment", "||blocked.example^"})
				env.ac.origin.filters = &model.FilterStatus{UserRules: rules}
				replica := &model.FilterStatus{UserRules: new([]string{"! comment ||blocked.example^"})}
				env.cl.EXPECT().Filtering().Return(replica, nil)
				env.cl.EXPECT().SetCustomRules(rules)
				if err := actionFilters(env.ac); err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should skip identical user rules", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{UserRules: new([]string{"! comment", "||blocked.example^"})}
				replica := &model.FilterStatus{UserRules: new([]string{"! comment", "||blocked.example^"})}
				env.cl.EXPECT().Filtering().Return(replica, nil)
				if err := actionFilters(env.ac); err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should have changed filtering config", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.Enabled = new(true)
				env.ac.origin.filters.Interval = new(123)
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().ToggleFiltering(*env.ac.origin.filters.Enabled, *env.ac.origin.filters.Interval)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should add a filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.Filters = new([]model.Filter{{Name: "foo", Url: "https://foo.bar"}})
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().AddFilter(false, model.Filter{Name: "foo", Url: "https://foo.bar"})
				env.cl.EXPECT().RefreshFilters(gm.Any())
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should delete a filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				rfLocal := &model.FilterStatus{Filters: new([]model.Filter{{Name: "foo", Url: "https://foo.bar"}})}
				env.cl.EXPECT().Filtering().Return(rfLocal, nil)
				env.cl.EXPECT().DeleteFilter(false, model.Filter{Name: "foo", Url: "https://foo.bar"})
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})
			t.Run("should update a filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.Filters = new(
					[]model.Filter{{Name: "foo", Url: "https://foo.bar", Enabled: true}},
				)
				rfLocal := &model.FilterStatus{Filters: new([]model.Filter{{Name: "foo", Url: "https://foo.bar"}})}
				env.cl.EXPECT().Filtering().Return(rfLocal, nil)
				env.cl.EXPECT().UpdateFilter(false, model.Filter{Name: "foo", Url: "https://foo.bar", Enabled: true})
				env.cl.EXPECT().RefreshFilters(gm.Any())
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should swap filter URLs between lists in one sync", func(t *testing.T) {
				env := newTestEnv(t)
				block := model.Filter{Name: "block", Url: "https://a.example", Enabled: true}
				allow := model.Filter{Name: "allow", Url: "https://b.example", Enabled: true}
				old := model.Filter{Name: "old", Url: block.Url}
				replica := &model.FilterStatus{
					Filters:          new([]model.Filter{allow}),
					WhitelistFilters: new([]model.Filter{old}),
				}
				env.ac.origin.filters = &model.FilterStatus{
					Filters:          new([]model.Filter{block}),
					WhitelistFilters: new([]model.Filter{allow}),
				}
				gm.InOrder(
					env.cl.EXPECT().Filtering().Return(replica, nil),
					env.cl.EXPECT().DeleteFilter(false, allow),
					env.cl.EXPECT().DeleteFilter(true, old),
					env.cl.EXPECT().AddFilter(false, block),
					env.cl.EXPECT().RefreshFilters(false),
					env.cl.EXPECT().AddFilter(true, allow),
					env.cl.EXPECT().RefreshFilters(true),
					env.cl.EXPECT().Filtering().Return(env.ac.origin.filters, nil),
				)
				for range 2 {
					if err := actionFilters(env.ac); err != nil {
						t.Fatal(err)
					}
				}
			})

			t.Run("should not remove a filter from an excluded whitelist", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.Features.Filters.Whitelist = false
				f := model.Filter{Url: "https://a.example"}
				env.ac.origin.filters = &model.FilterStatus{Filters: new([]model.Filter{f})}
				replica := &model.FilterStatus{WhitelistFilters: new([]model.Filter{f})}
				env.cl.EXPECT().Filtering().Return(replica, nil)
				env.cl.EXPECT().AddFilter(false, f).Return(env.te)
				if err := actionFilters(env.ac); !errors.Is(err, env.te) {
					t.Errorf("actionFilters() error = %v, want %v", err, env.te)
				}
			})

			t.Run("should leave the whitelist untouched if an earlier add fails", func(t *testing.T) {
				env := newTestEnv(t)
				first := model.Filter{Url: "https://first.example"}
				move := model.Filter{Url: "https://move.example"}
				env.ac.origin.filters = &model.FilterStatus{Filters: new([]model.Filter{first, move})}
				replica := &model.FilterStatus{
					WhitelistFilters: new([]model.Filter{move, {Url: "https://unrelated.example"}}),
				}
				env.cl.EXPECT().Filtering().Return(replica, nil)
				env.cl.EXPECT().AddFilter(false, first).Return(env.te)
				if err := actionFilters(env.ac); !errors.Is(err, env.te) {
					t.Errorf("actionFilters() error = %v, want %v", err, env.te)
				}
			})

			t.Run("should stop if removing a filter before a move fails", func(t *testing.T) {
				env := newTestEnv(t)
				move := model.Filter{Url: "https://move.example"}
				env.ac.origin.filters = &model.FilterStatus{Filters: new([]model.Filter{move})}
				replica := &model.FilterStatus{WhitelistFilters: new([]model.Filter{move})}
				env.cl.EXPECT().Filtering().Return(replica, nil)
				env.cl.EXPECT().DeleteFilter(true, move).Return(env.te)
				if err := actionFilters(env.ac); !errors.Is(err, env.te) {
					t.Errorf("actionFilters() error = %v, want %v", err, env.te)
				}
			})

			t.Run("should skip a failed move and continue with other filters", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = true
				move := model.Filter{Url: "https://move.example"}
				next := model.Filter{Url: "https://next.example"}
				env.ac.origin.filters = &model.FilterStatus{
					Filters:          new([]model.Filter{move}),
					WhitelistFilters: new([]model.Filter{next}),
				}
				replica := &model.FilterStatus{WhitelistFilters: new([]model.Filter{move})}
				gm.InOrder(
					env.cl.EXPECT().Filtering().Return(replica, nil),
					env.cl.EXPECT().DeleteFilter(true, move).Return(env.te),
					env.cl.EXPECT().AddFilter(true, next),
					env.cl.EXPECT().RefreshFilters(true),
				)
				if err := actionFilters(env.ac); err != nil {
					t.Fatal(err)
				}
			})

			t.Run("should abort after failed added filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = false
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.Filters = new([]model.Filter{{Name: "foo", Url: "https://foo.bar"}})
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().
					AddFilter(false, model.Filter{Name: "foo", Url: "https://foo.bar"}).
					Return(errors.New("test failure"))
				err := actionFilters(env.ac)
				if err == nil {
					t.Error("actionFilters() error = nil, want error")
				}
			})

			t.Run("should continue after failed added filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = true
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.Filters = new(
					[]model.Filter{{Name: "foo", Url: "https://foo.bar"}, {Name: "bar", Url: "https://bar.foo"}},
				)
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().
					AddFilter(false, model.Filter{Name: "foo", Url: "https://foo.bar"}).
					Return(errors.New("test failure"))
				env.cl.EXPECT().AddFilter(false, model.Filter{Name: "bar", Url: "https://bar.foo"})
				env.cl.EXPECT().RefreshFilters(gm.Any())
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			// --- Granular filter feature flag tests ---

			t.Run("should skip blacklist sync when Blacklist is disabled", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.Features.Filters.Blacklist = false
				env.ac.origin.filters = &model.FilterStatus{
					Filters:          new([]model.Filter{{Name: "bl", Url: "https://bl.example"}}),
					WhitelistFilters: new([]model.Filter{{Name: "wl", Url: "https://wl.example"}}),
				}
				env.cl.EXPECT().Filtering().Return(rf, nil)
				// Only whitelist add+refresh; no blacklist calls.
				env.cl.EXPECT().AddFilter(true, model.Filter{Name: "wl", Url: "https://wl.example"})
				env.cl.EXPECT().RefreshFilters(true)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should skip whitelist sync when Whitelist is disabled", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.Features.Filters.Whitelist = false
				env.ac.origin.filters = &model.FilterStatus{
					Filters:          new([]model.Filter{{Name: "bl", Url: "https://bl.example"}}),
					WhitelistFilters: new([]model.Filter{{Name: "wl", Url: "https://wl.example"}}),
				}
				env.cl.EXPECT().Filtering().Return(rf, nil)
				// Only blacklist add+refresh; no whitelist calls.
				env.cl.EXPECT().AddFilter(false, model.Filter{Name: "bl", Url: "https://bl.example"})
				env.cl.EXPECT().RefreshFilters(false)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should skip user rules sync when UserRules is disabled", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.Features.Filters.UserRules = false
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.UserRules = new([]string{"||example.com^"})
				// SetCustomRules must NOT be called.
				env.cl.EXPECT().Filtering().Return(rf, nil)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should only sync user rules when blacklist and whitelist are disabled", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.Features.Filters.Blacklist = false
				env.ac.cfg.Features.Filters.Whitelist = false
				env.ac.origin.filters = &model.FilterStatus{}
				env.ac.origin.filters.UserRules = new([]string{"||blocked.example^"})
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().SetCustomRules(env.ac.origin.filters.UserRules)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should add a whitelist filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{
					WhitelistFilters: new([]model.Filter{{Name: "wl", Url: "https://wl.example"}}),
				}
				env.cl.EXPECT().Filtering().Return(rf, nil)
				env.cl.EXPECT().AddFilter(true, model.Filter{Name: "wl", Url: "https://wl.example"})
				env.cl.EXPECT().RefreshFilters(true)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should delete a whitelist filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				rfLocal := &model.FilterStatus{
					WhitelistFilters: new([]model.Filter{{Name: "wl", Url: "https://wl.example"}}),
				}
				env.cl.EXPECT().Filtering().Return(rfLocal, nil)
				env.cl.EXPECT().DeleteFilter(true, model.Filter{Name: "wl", Url: "https://wl.example"})
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should update a whitelist filter", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{
					WhitelistFilters: new([]model.Filter{{Name: "wl", Url: "https://wl.example", Enabled: true}}),
				}
				rfLocal := &model.FilterStatus{
					WhitelistFilters: new([]model.Filter{{Name: "wl", Url: "https://wl.example"}}),
				}
				env.cl.EXPECT().Filtering().Return(rfLocal, nil)
				env.cl.EXPECT().UpdateFilter(true, model.Filter{Name: "wl", Url: "https://wl.example", Enabled: true})
				env.cl.EXPECT().RefreshFilters(true)
				err := actionFilters(env.ac)
				if err != nil {
					t.Errorf("actionFilters() error = %v, want nil", err)
				}
			})

			t.Run("should return error on Filtering() failure", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.filters = &model.FilterStatus{}
				env.cl.EXPECT().Filtering().Return(nil, env.te)
				err := actionFilters(env.ac)
				if err == nil {
					t.Error("actionFilters() error = nil, want error")
				}
			})
		})

		t.Run("actionDNSAccessLists", func(t *testing.T) {
			ral := &model.AccessList{}
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.accessList = &model.AccessList{}
				env.cl.EXPECT().AccessList().Return(ral, nil)
				err := actionDNSAccessLists(env.ac)
				if err != nil {
					t.Errorf("actionDNSAccessLists() error = %v, want nil", err)
				}
			})
			t.Run("should have access list changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.accessList = &model.AccessList{}
				ralLocal := &model.AccessList{BlockedHosts: new([]string{"foo"})}
				env.cl.EXPECT().AccessList().Return(ralLocal, nil)
				env.cl.EXPECT().SetAccessList(env.ac.origin.accessList)
				err := actionDNSAccessLists(env.ac)
				if err != nil {
					t.Errorf("actionDNSAccessLists() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionDNSServerConfig", func(t *testing.T) {
			rdc := &model.DNSConfig{}
			t.Run("should ignore only the local DNS fields", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.replica.DNSConfigExcludedFields = []string{"upstream_mode"}
				env.ac.origin.dnsConfig = &model.DNSConfig{UpstreamMode: new(model.DNSConfigUpstreamModeParallel)}
				current := &model.DNSConfig{UpstreamMode: new(model.DNSConfigUpstreamModeLoadBalance)}
				env.cl.EXPECT().DNSConfig().Return(current, nil)
				if err := actionDNSServerConfig(env.ac); err != nil {
					t.Fatal(err)
				}

				env.ac.origin.dnsConfig.UpstreamTimeout = new(10)
				env.cl.EXPECT().DNSConfig().Return(current, nil)
				env.cl.EXPECT().SetDNSConfig(&model.DNSConfig{UpstreamTimeout: new(10)})
				if err := actionDNSServerConfig(env.ac); err != nil {
					t.Fatal(err)
				}
			})
			t.Run("should omit local fields from updates for this replica only", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.replica.DNSConfigExcludedFields = []string{
					"upstream_mode", "upstream_timeout", "cache_enabled", "cache_size",
					"cache_ttl_min", "cache_ttl_max", "cache_optimistic",
				}
				source := &model.DNSConfig{
					UpstreamMode: new(model.DNSConfigUpstreamModeParallel), UpstreamTimeout: new(10),
					CacheEnabled: new(true), CacheSize: new(4096), CacheOptimistic: new(false),
					CacheTtlMin: new(0), CacheTtlMax: new(60),
					UpstreamDns: new([]string{"192.0.2.1"}),
				}
				env.ac.origin.dnsConfig = source.Clone()
				current := &model.DNSConfig{UpstreamMode: new(model.DNSConfigUpstreamMode(""))}
				want := &model.DNSConfig{UpstreamDns: source.UpstreamDns}
				gm.InOrder(
					env.cl.EXPECT().DNSConfig().Return(current, nil),
					env.cl.EXPECT().SetDNSConfig(want),
					env.cl.EXPECT().DNSConfig().Return(current, nil),
					env.cl.EXPECT().SetDNSConfig(source),
				)
				if err := actionDNSServerConfig(env.ac); err != nil {
					t.Fatal(err)
				}
				if current.UpstreamMode == nil || *current.UpstreamMode != "" {
					t.Error("changed the replica snapshot")
				}
				env.ac.replica = types.Replica{}
				if err := actionDNSServerConfig(env.ac); err != nil {
					t.Fatal(err)
				}
			})
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dnsConfig = &model.DNSConfig{}
				env.cl.EXPECT().DNSConfig().Return(rdc, nil)
				err := actionDNSServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDNSServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have no changes when EdnsCsUseCustom is false and EdnsCsCustomIp differs", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dnsConfig = &model.DNSConfig{
					EdnsCsUseCustom: new(false),
					EdnsCsCustomIp:  new("1.1.1.1"),
				}
				rdcLocal := &model.DNSConfig{
					EdnsCsUseCustom: new(false),
					EdnsCsCustomIp:  new("8.8.8.8"),
				}
				env.cl.EXPECT().DNSConfig().Return(rdcLocal, nil)
				err := actionDNSServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDNSServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have dns config changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dnsConfig = &model.DNSConfig{}
				rdcLocal := &model.DNSConfig{BootstrapDns: new([]string{"foo"})}
				env.cl.EXPECT().DNSConfig().Return(rdcLocal, nil)
				env.cl.EXPECT().SetDNSConfig(env.ac.origin.dnsConfig)
				err := actionDNSServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDNSServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should normalize an empty upstream mode before posting", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dnsConfig = &model.DNSConfig{
					UpstreamMode: new(model.DNSConfigUpstreamMode("")),
				}
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				env.cl.EXPECT().SetDNSConfig(&model.DNSConfig{
					UpstreamMode: new(model.DNSConfigUpstreamModeLoadBalance),
				})
				err := actionDNSServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDNSServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should not post if replica reports an empty upstream mode", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dnsConfig = &model.DNSConfig{
					UpstreamMode: new(model.DNSConfigUpstreamMode("")),
				}
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{
					UpstreamMode: new(model.DNSConfigUpstreamMode("")),
				}, nil)
				err := actionDNSServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDNSServerConfig() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionDHCPServerConfig", func(t *testing.T) {
			t.Run("should ignore dynamic leases but sync the lease duration", func(t *testing.T) {
				env := newTestEnv(t)
				v6 := model.DhcpConfigV6{RangeStart: new("2001:db8::10"), LeaseDuration: new(3600)}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V6:     v6,
					Leases: []model.DhcpLease{{Ip: "2001:db8::11", Hostname: "laptop"}},
				}
				replica := &model.DhcpStatus{V6: v6}
				env.cl.EXPECT().DhcpConfig().Return(replica, nil).Times(2)
				if err := actionDHCPServerConfig(env.ac); err != nil {
					t.Fatalf("actionDHCPServerConfig() error = %v", err)
				}

				replica.V6.LeaseDuration = new(7200)
				env.cl.EXPECT().SetDhcpConfig(env.ac.origin.dhcpServerConfig)
				if err := actionDHCPServerConfig(env.ac); err != nil {
					t.Errorf("actionDHCPServerConfig() error = %v", err)
				}
			})
			t.Run("should sync static leases separately", func(t *testing.T) {
				env := newTestEnv(t)
				v6 := model.DhcpConfigV6{RangeStart: new("2001:db8::10")}
				lease := model.DhcpStaticLease{Mac: "02:00:00:00:00:01", Ip: "2001:db8::12", Hostname: "printer"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V6:           v6,
					StaticLeases: []model.DhcpStaticLease{lease},
				}
				env.cl.EXPECT().DhcpConfig().Return(&model.DhcpStatus{V6: v6}, nil).Times(2)
				env.cl.EXPECT().AddDHCPStaticLease(lease)

				if err := actionDHCPServerConfig(env.ac); err != nil {
					t.Fatalf("actionDHCPServerConfig() error = %v", err)
				}
				if err := actionDHCPStaticLeases(env.ac); err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v", err)
				}
			})
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V4: model.DhcpConfigV4{
						GatewayIp:  "1.2.3.4",
						RangeStart: "1.2.3.5",
						RangeEnd:   "1.2.3.6",
						SubnetMask: "255.255.255.0",
					},
				}
				env.w.cfg.Features.DHCP.StaticLeases = false
				rsc := &model.DhcpStatus{V4: env.ac.origin.dhcpServerConfig.V4}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				err := actionDHCPServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDHCPServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should have changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V4: model.DhcpConfigV4{
						GatewayIp:  "1.2.3.4",
						RangeStart: "1.2.3.5",
						RangeEnd:   "1.2.3.6",
						SubnetMask: "255.255.255.0",
					},
				}
				env.w.cfg.Features.DHCP.StaticLeases = false
				rscLocal := &model.DhcpStatus{Enabled: true}
				env.cl.EXPECT().DhcpConfig().Return(rscLocal, nil)
				env.cl.EXPECT().SetDhcpConfig(env.ac.origin.dhcpServerConfig)
				err := actionDHCPServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDHCPServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should use replica interface name", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V4: model.DhcpConfigV4{
						GatewayIp:  "1.2.3.4",
						RangeStart: "1.2.3.5",
						RangeEnd:   "1.2.3.6",
						SubnetMask: "255.255.255.0",
					},
				}
				env.w.cfg.Features.DHCP.StaticLeases = false
				env.ac.replica.InterfaceName = "foo"
				rsc := &model.DhcpStatus{}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				oscClone := env.ac.origin.dhcpServerConfig.Clone()
				oscClone.InterfaceName = "foo"
				env.cl.EXPECT().SetDhcpConfig(oscClone)
				err := actionDHCPServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDHCPServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should enable the target dhcp server", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V4: model.DhcpConfigV4{
						GatewayIp:  "1.2.3.4",
						RangeStart: "1.2.3.5",
						RangeEnd:   "1.2.3.6",
						SubnetMask: "255.255.255.0",
					},
				}
				env.w.cfg.Features.DHCP.StaticLeases = false
				env.ac.replica.DHCPServerEnabled = new(true)
				rsc := &model.DhcpStatus{}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				oscClone := env.ac.origin.dhcpServerConfig.Clone()
				oscClone.Enabled = true
				env.cl.EXPECT().SetDhcpConfig(oscClone)
				err := actionDHCPServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDHCPServerConfig() error = %v, want nil", err)
				}
			})
			t.Run("should not sync empty IPv4", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					V4: model.DhcpConfigV4{
						GatewayIp:  "1.2.3.4",
						RangeStart: "1.2.3.5",
						RangeEnd:   "1.2.3.6",
						SubnetMask: "255.255.255.0",
					},
				}
				env.w.cfg.Features.DHCP.StaticLeases = false
				env.ac.replica.DHCPServerEnabled = new(false)
				env.ac.origin.dhcpServerConfig.V4 = model.DhcpConfigV4{
					GatewayIp: "",
				}
				err := actionDHCPServerConfig(env.ac)
				if err != nil {
					t.Errorf("actionDHCPServerConfig() error = %v, want nil", err)
				}
			})
		})

		t.Run("actionDHCPStaticLeases", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{
						{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"},
					},
				}
				rsc := &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{
						{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"},
					},
				}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				err := actionDHCPStaticLeases(env.ac)
				if err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v, want nil", err)
				}
			})
			t.Run("should add static lease", func(t *testing.T) {
				env := newTestEnv(t)
				lease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{lease},
				}
				rsc := &model.DhcpStatus{}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				env.cl.EXPECT().AddDHCPStaticLease(lease).Return(nil)
				err := actionDHCPStaticLeases(env.ac)
				if err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v, want nil", err)
				}
			})
			t.Run("should update static lease", func(t *testing.T) {
				env := newTestEnv(t)
				oldLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"}
				newLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.5", Hostname: "host1"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{newLease},
				}
				rsc := &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{oldLease},
				}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				env.cl.EXPECT().UpdateDHCPStaticLease(newLease).Return(nil)
				err := actionDHCPStaticLeases(env.ac)
				if err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v, want nil", err)
				}
			})
			t.Run("should delete static lease", func(t *testing.T) {
				env := newTestEnv(t)
				oldLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{}
				rsc := &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{oldLease},
				}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				env.cl.EXPECT().DeleteDHCPStaticLease(oldLease).Return(nil)
				err := actionDHCPStaticLeases(env.ac)
				if err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v, want nil", err)
				}
			})
			t.Run("should handle update error with continueOnError", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = true
				oldLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"}
				newLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.5", Hostname: "host1"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{newLease},
				}
				rsc := &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{oldLease},
				}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				env.cl.EXPECT().UpdateDHCPStaticLease(newLease).Return(errors.New("update error"))
				err := actionDHCPStaticLeases(env.ac)
				if err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v, want nil", err)
				}
			})
			t.Run("should fail on update error without continueOnError", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = false
				oldLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"}
				newLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.5", Hostname: "host1"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{newLease},
				}
				rsc := &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{oldLease},
				}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				env.cl.EXPECT().UpdateDHCPStaticLease(newLease).Return(errors.New("update error"))
				err := actionDHCPStaticLeases(env.ac)
				if err == nil {
					t.Error("actionDHCPStaticLeases() error = nil, want error")
				}
			})
			t.Run("should apply updates before adds when an IP moves to another MAC", func(t *testing.T) {
				env := newTestEnv(t)
				// replica: mac1 holds 1.2.3.4
				// origin:  mac2 takes 1.2.3.4, mac1 moves to 1.2.3.5
				oldLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.4", Hostname: "host1"}
				movedLease := model.DhcpStaticLease{Mac: "mac1", Ip: "1.2.3.5", Hostname: "host1-old"}
				newLease := model.DhcpStaticLease{Mac: "mac2", Ip: "1.2.3.4", Hostname: "host1"}
				env.ac.origin.dhcpServerConfig = &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{newLease, movedLease},
				}
				rsc := &model.DhcpStatus{
					StaticLeases: []model.DhcpStaticLease{oldLease},
				}
				env.cl.EXPECT().DhcpConfig().Return(rsc, nil)
				gm.InOrder(
					env.cl.EXPECT().UpdateDHCPStaticLease(movedLease).Return(nil),
					env.cl.EXPECT().AddDHCPStaticLease(newLease).Return(nil),
				)
				err := actionDHCPStaticLeases(env.ac)
				if err != nil {
					t.Errorf("actionDHCPStaticLeases() error = %v, want nil", err)
				}
			})
		})

		t.Run("tlsConfig", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.tlsConfig = &model.TlsConfig{ServerName: new("example.com")}
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{ServerName: new("example.com")}, nil)
				err := tlsConfig(env.ac)
				if err != nil {
					t.Errorf("tlsConfig() error = %v, want nil", err)
				}
			})
			t.Run("should update TLSConfig", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.origin.tlsConfig = &model.TlsConfig{ServerName: new("example.com")}
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{ServerName: new("other.com")}, nil)
				env.cl.EXPECT().SetTLSConfig(env.ac.origin.tlsConfig).Return(nil)
				err := tlsConfig(env.ac)
				if err != nil {
					t.Errorf("tlsConfig() error = %v, want nil", err)
				}
			})
			t.Run("should continue on update error with continueOnError", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = true
				env.ac.origin.tlsConfig = &model.TlsConfig{ServerName: new("example.com")}
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{ServerName: new("other.com")}, nil)
				env.cl.EXPECT().SetTLSConfig(env.ac.origin.tlsConfig).Return(errors.New("update error"))
				err := tlsConfig(env.ac)
				if err != nil {
					t.Errorf("tlsConfig() error = %v, want nil", err)
				}
			})
			t.Run("should fail on update error without continueOnError", func(t *testing.T) {
				env := newTestEnv(t)
				env.ac.cfg.ContinueOnError = false
				env.ac.origin.tlsConfig = &model.TlsConfig{ServerName: new("example.com")}
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{ServerName: new("other.com")}, nil)
				env.cl.EXPECT().SetTLSConfig(env.ac.origin.tlsConfig).Return(errors.New("update error"))
				err := tlsConfig(env.ac)
				if err == nil {
					t.Error("tlsConfig() error = nil, want error")
				}
			})
		})

		t.Run("sync", func(t *testing.T) {
			t.Run("should have no changes", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg = &types.Config{
					Origin:  &types.AdGuardInstance{},
					Replica: &types.Replica{URL: "foo"},
					Features: types.Features{
						DHCP: types.DHCP{
							ServerConfig: true,
							StaticLeases: true,
						},
						DNS: types.DNS{
							ServerConfig: true,
							Rewrites:     true,
							AccessLists:  true,
						},
						Filters: types.FiltersType{
							Blacklist: true,
							Whitelist: true,
							UserRules: true,
						},
						ClientSettings:  true,
						Services:        true,
						GeneralSettings: true,
						StatsConfig:     true,
						QueryLogConfig:  true,
						TLSConfig:       true,
					},
				}
				// origin
				env.cl.EXPECT().Host().Times(2)
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil)
				env.cl.EXPECT().Parental()
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				env.cl.EXPECT().SafeBrowsing()
				env.cl.EXPECT().RewriteSettings().Return(&model.RewriteSettings{}, nil).AnyTimes()
				env.cl.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil)
				env.cl.EXPECT().BlockedServicesSchedule()
				env.cl.EXPECT().Filtering().Return(&model.FilterStatus{}, nil)
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil)
				env.cl.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil)
				env.cl.EXPECT().StatsConfig().Return(&model.PutStatsConfigUpdateRequest{}, nil)
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				env.cl.EXPECT().DhcpConfig().Return(&model.DhcpStatus{}, nil)
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)

				// replica
				env.cl.EXPECT().Host()
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil)
				env.cl.EXPECT().Parental()
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				env.cl.EXPECT().SafeBrowsing()
				env.cl.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil)
				env.cl.EXPECT().StatsConfig().Return(&model.PutStatsConfigUpdateRequest{}, nil)
				env.cl.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil)
				env.cl.EXPECT().AddRewriteEntries()
				env.cl.EXPECT().DeleteRewriteEntries()
				env.cl.EXPECT().UpdateRewriteEntries()
				env.cl.EXPECT().Filtering().Return(&model.FilterStatus{}, nil)
				env.cl.EXPECT().BlockedServicesSchedule()
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil)
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				env.cl.EXPECT().DhcpConfig().Return(&model.DhcpStatus{}, nil)
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)
				env.w.sync()
			})
			t.Run("should not sync DHCP", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg = &types.Config{
					Origin:  &types.AdGuardInstance{},
					Replica: &types.Replica{URL: "foo"},
					Features: types.Features{
						DHCP: types.DHCP{
							ServerConfig: false,
							StaticLeases: false,
						},
						DNS: types.DNS{
							ServerConfig: true,
							Rewrites:     true,
							AccessLists:  true,
						},
						Filters: types.FiltersType{
							Blacklist: true,
							Whitelist: true,
							UserRules: true,
						},
						ClientSettings:  true,
						Services:        true,
						GeneralSettings: true,
						StatsConfig:     true,
						QueryLogConfig:  true,
						TLSConfig:       true,
					},
				}
				// origin
				env.cl.EXPECT().Host().Times(2)
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil)
				env.cl.EXPECT().Parental()
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				env.cl.EXPECT().SafeBrowsing()
				env.cl.EXPECT().RewriteSettings().Return(&model.RewriteSettings{}, nil).AnyTimes()
				env.cl.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil)
				env.cl.EXPECT().BlockedServicesSchedule()
				env.cl.EXPECT().Filtering().Return(&model.FilterStatus{}, nil)
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil)
				env.cl.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil)
				env.cl.EXPECT().StatsConfig().Return(&model.PutStatsConfigUpdateRequest{}, nil)
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)

				// replica
				env.cl.EXPECT().Host()
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil)
				env.cl.EXPECT().Parental()
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				env.cl.EXPECT().SafeBrowsing()
				env.cl.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil)
				env.cl.EXPECT().StatsConfig().Return(&model.PutStatsConfigUpdateRequest{}, nil)
				env.cl.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil)
				env.cl.EXPECT().AddRewriteEntries()
				env.cl.EXPECT().DeleteRewriteEntries()
				env.cl.EXPECT().UpdateRewriteEntries()
				env.cl.EXPECT().Filtering().Return(&model.FilterStatus{}, nil)
				env.cl.EXPECT().BlockedServicesSchedule()
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil)
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)
				env.w.sync()
			})
			t.Run("origin version is too small", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg = &types.Config{
					Origin:  &types.AdGuardInstance{},
					Replica: &types.Replica{URL: "foo"},
				}
				// origin
				env.cl.EXPECT().Host()
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: "v0.106.9"}, nil)
				if err := env.w.syncOnce(); err == nil {
					t.Error("syncOnce() accepted an unsupported origin version")
				}
			})
			t.Run("replica version is too small", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg = &types.Config{
					Origin:  &types.AdGuardInstance{},
					Replica: &types.Replica{URL: "foo"},
					Features: types.Features{
						DHCP: types.DHCP{
							ServerConfig: true,
							StaticLeases: true,
						},
						DNS: types.DNS{
							ServerConfig: true,
							Rewrites:     true,
							AccessLists:  true,
						},
						Filters: types.FiltersType{
							Blacklist: true,
							Whitelist: true,
							UserRules: true,
						},
						ClientSettings:  true,
						Services:        true,
						GeneralSettings: true,
						StatsConfig:     true,
						QueryLogConfig:  true,
						TLSConfig:       true,
					},
				}
				// origin
				env.cl.EXPECT().Host()
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil)
				env.cl.EXPECT().Parental()
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				env.cl.EXPECT().SafeBrowsing()
				env.cl.EXPECT().RewriteSettings().Return(&model.RewriteSettings{}, nil).AnyTimes()
				env.cl.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil)
				env.cl.EXPECT().BlockedServicesSchedule()
				env.cl.EXPECT().Filtering().Return(&model.FilterStatus{}, nil)
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil)
				env.cl.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil)
				env.cl.EXPECT().StatsConfig().Return(&model.PutStatsConfigUpdateRequest{}, nil)
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				env.cl.EXPECT().DhcpConfig().Return(&model.DhcpStatus{}, nil)
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)

				// replica
				env.cl.EXPECT().Host().Times(2)
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: "v0.106.9"}, nil)
				if err := env.w.syncOnce(); err == nil {
					t.Error("syncOnce() accepted an unsupported replica version")
				}
			})
		})

		t.Run("Sync", func(t *testing.T) {
			t.Run("should fail on empty origin URL", func(t *testing.T) {
				err := Sync(&types.Config{Origin: &types.AdGuardInstance{URL: ""}})
				if err == nil || err.Error() != "origin URL is required" {
					t.Errorf("Sync() error = %v, want error: origin URL is required", err)
				}
			})
			t.Run("should fail on empty replicas", func(t *testing.T) {
				err := Sync(&types.Config{Origin: &types.AdGuardInstance{URL: "http://origin"}})
				if err == nil || err.Error() != "no replicas configured" {
					t.Errorf("Sync() error = %v, want error: no replicas configured", err)
				}
			})
			t.Run("should fail on invalid cron", func(t *testing.T) {
				cfg := &types.Config{
					Origin:   &types.AdGuardInstance{URL: "http://origin"},
					Replicas: []types.Replica{{URL: "http://replica"}},
					Cron:     "invalid",
				}
				err := Sync(cfg)
				if err == nil {
					t.Error("Sync() error = nil, want error")
				}
			})
			for _, tc := range []struct {
				name            string
				failStatus      int32
				wantStatusCalls int32
			}{
				{"success", 0, 3},
				{"origin fails", 1, 1},
				{"first replica fails", 2, 3},
				{"last replica fails", 3, 3},
			} {
				t.Run(tc.name, func(t *testing.T) {
					// Fail by call order since the order of unique replicas is unspecified.
					var calls atomic.Int32
					server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
						switch r.URL.Path {
						case "/control/status", "/a/status", "/b/status":
							if calls.Add(1) == tc.failStatus {
								w.WriteHeader(http.StatusServiceUnavailable)
								return
							}
							_, _ = fmt.Fprintf(w, `{"version":%q}`, versions.MinAgh)
						case "/control/rewrite/list":
							_, _ = w.Write([]byte("[]"))
						default:
							_, _ = w.Write([]byte("{}"))
						}
					}))
					defer server.Close()

					cfg := &types.Config{
						RunOnStart: true,
						Origin:     &types.AdGuardInstance{URL: server.URL},
						Replicas:   []types.Replica{{URL: server.URL, APIPath: "a"}, {URL: server.URL, APIPath: "b"}},
					}
					if err := cfg.Init(); err != nil {
						t.Fatal(err)
					}
					if err := Sync(cfg); (err != nil) != (tc.failStatus != 0) {
						t.Errorf("Sync() error = %v, failed status call = %d", err, tc.failStatus)
					}
					if got := calls.Load(); got != tc.wantStatusCalls {
						t.Errorf("status calls = %d, want %d", got, tc.wantStatusCalls)
					}
				})
			}
		})

		t.Run("worker.status", func(t *testing.T) {
			t.Run("should return status", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin", WebHost: "origin"}
				env.w.cfg.Replicas = []types.Replica{{URL: "http://replica", WebHost: "replica"}}

				env.cl.EXPECT().Status().Return(&model.ServerStatus{ProtectionEnabled: true}, nil).Times(2)
				env.cl.EXPECT().Host().Return("origin").AnyTimes()

				s := env.w.status()
				if s == nil {
					t.Fatal("status() returned nil")
				}
				if s.Origin.Host != "origin" {
					t.Errorf("status().Origin.Host = %s, want origin", s.Origin.Host)
				}
				if len(s.Replicas) != 1 {
					t.Errorf("len(status().Replicas) = %d, want 1", len(s.Replicas))
				}
				if s.Replicas[0].Host != "replica" {
					t.Errorf("status().Replicas[0].Host = %s, want replica", s.Replicas[0].Host)
				}
			})
		})

		t.Run("worker.getStatus", func(t *testing.T) {
			t.Run("should handle client creation error", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin"}
				env.w.createClient = func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
					return nil, errors.New("creation error")
				}
				st := env.w.getStatus(types.AdGuardInstance{WebHost: "host", WebURL: "url"})
				if st.Status != StatusDanger || st.Error != "creation error" {
					t.Errorf("getStatus() status = %s, error = %s", st.Status, st.Error)
				}
			})
			t.Run("should handle setup needed error", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Status().Return(nil, client.ErrSetupNeeded)
				st := env.w.getStatus(types.AdGuardInstance{WebHost: "host", WebURL: "url"})
				if st.Status != StatusWarning || st.Error != client.ErrSetupNeeded.Error() {
					t.Errorf("getStatus() status = %s, error = %s", st.Status, st.Error)
				}
			})
		})
		t.Run("worker.sync", func(t *testing.T) {
			t.Run("should handle client creation error", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin"}
				env.w.createClient = func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
					return nil, env.te
				}
				if err := env.w.syncOnce(); !errors.Is(err, env.te) {
					t.Errorf("syncOnce() error = %v, want %v", err, env.te)
				}
				if env.w.running.Load() {
					t.Error("worker should not be running")
				}
			})
			t.Run("should handle status error", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin"}
				env.cl.EXPECT().Status().Return(nil, errors.New("status error"))
				env.cl.EXPECT().Host().Return("origin")
				env.w.sync()
			})
			t.Run("should handle profileInfo error", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin"}
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().Host().Return("origin")
				env.cl.EXPECT().ProfileInfo().Return(nil, env.te)
				if err := env.w.syncOnce(); !errors.Is(err, env.te) {
					t.Errorf("syncOnce() error = %v, want %v", err, env.te)
				}
			})
			t.Run("should prefetch DHCP and TLS if replica enables them even if global disabled", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Features.DHCP.ServerConfig = false
				env.w.cfg.Features.DHCP.StaticLeases = false
				env.w.cfg.Features.TLSConfig = false

				replicaFeat := types.NewFeatures(false)
				replicaFeat.DHCP.ServerConfig = true
				replicaFeat.TLSConfig = true

				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin"}
				env.w.cfg.Replicas = []types.Replica{{
					URL:      "http://replica",
					Features: &replicaFeat,
				}}

				clOrigin := clientmock.NewMockClient(env.mockCtrl)
				clReplica := clientmock.NewMockClient(env.mockCtrl)

				env.w.createClient = func(instance types.AdGuardInstance, _ time.Duration) (client.Client, error) {
					if instance.URL == "http://origin" {
						return clOrigin, nil
					}
					return clReplica, nil
				}

				clOrigin.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil).AnyTimes()
				clOrigin.EXPECT().Host().Return("origin").AnyTimes()
				clOrigin.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil)
				clOrigin.EXPECT().Parental().Return(false, nil)
				clOrigin.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil)
				clOrigin.EXPECT().SafeBrowsing().Return(false, nil)
				clOrigin.EXPECT().RewriteSettings().Return(&model.RewriteSettings{}, nil)
				clOrigin.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil)
				clOrigin.EXPECT().BlockedServicesSchedule().Return(&model.BlockedServicesSchedule{}, nil)
				clOrigin.EXPECT().Filtering().Return(&model.FilterStatus{}, nil)
				clOrigin.EXPECT().Clients().Return(&model.Clients{}, nil)
				clOrigin.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil)
				clOrigin.EXPECT().StatsConfig().Return(&model.GetStatsConfigResponse{}, nil)
				clOrigin.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				clOrigin.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil)
				// DHCP and TLS should be fetched from origin because replica enabled them!
				clOrigin.EXPECT().DhcpConfig().Return(&model.DhcpStatus{}, nil)
				clOrigin.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)

				clReplica.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil).AnyTimes()
				clReplica.EXPECT().Host().Return("replica").AnyTimes()
				clReplica.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil)

				env.w.sync()
			})
		})
		t.Run("worker.syncTo", func(t *testing.T) {
			t.Run("should handle client creation error", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.createClient = func(_ types.AdGuardInstance, _ time.Duration) (client.Client, error) {
					return nil, env.te
				}
				if err := env.w.syncTo(l, env.ac.origin, types.Replica{}); !errors.Is(err, env.te) {
					t.Errorf("syncTo() error = %v, want %v", err, env.te)
				}
			})
			t.Run("should handle status error", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.ContinueOnError = true
				env.cl.EXPECT().Status().Return(nil, env.te)
				env.cl.EXPECT().Host().Return("replica").AnyTimes()
				if err := env.w.syncTo(l, env.ac.origin, types.Replica{}); !errors.Is(err, env.te) {
					t.Errorf("syncTo() error = %v, want %v", err, env.te)
				}
			})
			t.Run("should handle version mismatch", func(t *testing.T) {
				env := newTestEnv(t)
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: "v0.107.0"}, nil)
				env.cl.EXPECT().Host().Return("replica").AnyTimes()
				env.ac.origin.status.Version = versions.MinAgh
				if err := env.w.syncTo(l, env.ac.origin, types.Replica{}); err == nil {
					t.Error("syncTo() accepted an unsupported replica version")
				}
			})
			t.Run("should only tolerate action errors with continueOnError", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Features = types.Features{ClientSettings: true, DNS: types.DNS{AccessLists: true}}
				env.ac.origin.status.Version = versions.MinAgh
				env.ac.origin.accessList = &model.AccessList{}
				env.cl.EXPECT().Status().Return(env.ac.origin.status, nil).Times(2)
				env.cl.EXPECT().Host().Return("replica").AnyTimes()
				env.cl.EXPECT().Clients().Return(nil, env.te).Times(2)

				if err := env.w.syncTo(l, env.ac.origin, types.Replica{}); !errors.Is(err, env.te) {
					t.Errorf("syncTo() error = %v, want %v", err, env.te)
				}
				env.w.cfg.ContinueOnError = true
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil)
				if err := env.w.syncTo(l, env.ac.origin, types.Replica{}); err != nil {
					t.Errorf("syncTo() error = %v, want nil", err)
				}
			})
			t.Run("should only execute actions enabled for replica with custom features", func(t *testing.T) {
				env := newTestEnv(t)
				replicaFeatures := types.NewFeatures(false)
				replicaFeatures.ClientSettings = true

				replicaInst := types.Replica{
					URL:      "http://replica",
					Features: &replicaFeatures,
				}
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil)
				env.cl.EXPECT().Host().Return("replica").AnyTimes()
				// Only ClientSettings should be synced
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil)

				originData := &origin{
					status:  &model.ServerStatus{Version: versions.MinAgh},
					clients: &model.Clients{},
				}
				if err := env.w.syncTo(l, originData, replicaInst); err != nil {
					t.Errorf("syncTo() error = %v, want nil", err)
				}
			})
		})
		t.Run("runOnStartAsync", func(t *testing.T) {
			t.Run("should run sync asynchronously", func(t *testing.T) {
				env := newTestEnv(t)
				env.w.cfg.Origin = &types.AdGuardInstance{URL: "http://origin"}
				cfg := &types.Config{RunOnStart: true, Origin: env.w.cfg.Origin}
				env.cl.EXPECT().Status().Return(&model.ServerStatus{Version: versions.MinAgh}, nil).AnyTimes()
				env.cl.EXPECT().Host().Return("origin").AnyTimes()
				env.cl.EXPECT().ProfileInfo().Return(&model.ProfileInfo{}, nil).AnyTimes()
				env.cl.EXPECT().Parental().Return(false, nil).AnyTimes()
				env.cl.EXPECT().SafeSearchConfig().Return(&model.SafeSearchConfig{}, nil).AnyTimes()
				env.cl.EXPECT().SafeBrowsing().Return(false, nil).AnyTimes()
				env.cl.EXPECT().RewriteSettings().Return(&model.RewriteSettings{}, nil).AnyTimes()
				env.cl.EXPECT().RewriteEntries().Return(&model.RewriteEntries{}, nil).AnyTimes()
				env.cl.EXPECT().BlockedServicesSchedule().Return(&model.BlockedServicesSchedule{}, nil).AnyTimes()
				env.cl.EXPECT().Filtering().Return(&model.FilterStatus{}, nil).AnyTimes()
				env.cl.EXPECT().Clients().Return(&model.Clients{}, nil).AnyTimes()
				env.cl.EXPECT().QueryLogConfig().Return(&model.GetQueryLogConfigResponse{}, nil).AnyTimes()
				env.cl.EXPECT().StatsConfig().Return(&model.GetStatsConfigResponse{}, nil).AnyTimes()
				env.cl.EXPECT().AccessList().Return(&model.AccessList{}, nil).AnyTimes()
				env.cl.EXPECT().DNSConfig().Return(&model.DNSConfig{}, nil).AnyTimes()
				env.cl.EXPECT().DhcpConfig().Return(&model.DhcpStatus{}, nil).AnyTimes()
				env.cl.EXPECT().TLSConfig().Return(&model.TlsConfig{}, nil).AnyTimes()

				runOnStartAsync(cfg, env.w)
				time.Sleep(100 * time.Millisecond) // Give it a bit of time to run
			})
		})
	})
}
