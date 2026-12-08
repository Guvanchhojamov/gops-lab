/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package controller

import (
	"context"
	"gops-lab/projects/k8s-operator/internal/manifests"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	observabilityv1alpha1 "gops-lab/projects/k8s-operator/api/v1alpha1"
)

var _ = Describe("LogStack Controller", func() {
	Context("When reconciling a resource", func() {
		const (
			resourceName      = "test-logstack"
			resourceNamespace = "default"
			timeout           = time.Second * 10
			interval          = time.Millisecond * 250
		)

		ctx := context.Background()

		typeNamespacedName := types.NamespacedName{
			Name:      resourceName,
			Namespace: resourceNamespace,
		}
		logstack := &observabilityv1alpha1.LogStack{}

		//BeforeEach(func() {
		//	By("creating the custom resource for the Kind LogStack")
		//	err := k8sClient.Get(ctx, typeNamespacedName, logstack)
		//	if err != nil && errors.IsNotFound(err) {
		//		resource := &observabilityv1alpha1.LogStack{
		//			ObjectMeta: metav1.ObjectMeta{
		//				Name:      resourceName,
		//				Namespace: resourceNamespace,
		//			},
		//			// TODO(user): Specify other spec details if needed.
		//		}
		//		Expect(k8sClient.Create(ctx, resource)).To(Succeed())
		//	}
		//})

		AfterEach(func() {
			stack := &observabilityv1alpha1.LogStack{}

			err := k8sClient.Get(ctx, typeNamespacedName, stack)
			if err == nil {
				Expect(k8sClient.Delete(ctx, stack)).To(Succeed())
				reconciler := &LogStackReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
				_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			}
		})

		It("should register configmap, finalizer, deployment and clean up on delete", func() {
			By("Creating new LogStack CR")
			stack := &observabilityv1alpha1.LogStack{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: resourceNamespace,
				},
				Spec: observabilityv1alpha1.LogStackSpec{
					Replicas:       2,
					Image:          "nginx:alpine",
					RetentionHours: 72,
				},
			}
			Expect(k8sClient.Create(ctx, stack)).To(Succeed())
			Expect(k8sClient.Get(ctx, typeNamespacedName, stack)).To(Succeed())

			reconciler := &LogStackReconciler{
				Client: k8sClient,
				Scheme: k8sClient.Scheme(),
			}
			By("First reconcile: Create the finalizer")
			_, err := reconciler.Reconcile(ctx, reconcile.Request{
				NamespacedName: typeNamespacedName,
			})

			Expect(err).ToNot(HaveOccurred())

			Eventually(func() bool {
				if err := k8sClient.Get(ctx, typeNamespacedName, logstack); err != nil {
					return false
				}
				return controllerutil.ContainsFinalizer(logstack, logStackFinalizer)
			}, timeout, interval).Should(BeTrue())

			By("Second reconcile: Create the configmap and deployment")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).ToNot(HaveOccurred())

			cm := &corev1.ConfigMap{}
			Expect(k8sClient.Get(ctx,
				types.NamespacedName{
					Name:      manifests.ConfigMapName(resourceName),
					Namespace: resourceNamespace,
				}, cm)).To(Succeed())
			Expect(cm.Data["logi-config.yaml"]).To(ContainSubstring("retention_period: 72h"))

			dep := &appsv1.Deployment{}
			Expect(k8sClient.Get(ctx,
				types.NamespacedName{
					Name:      manifests.DeploymentName(resourceName),
					Namespace: resourceNamespace,
				}, dep)).To(Succeed())
			Expect(*dep.Spec.Replicas).To(BeEquivalentTo(2))
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:alpine"))

			By("Deleting LogStack CR: runs finalizer and unblocks deletion")
			Expect(k8sClient.Delete(ctx, logstack)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).ToNot(HaveOccurred())

			Eventually(func() bool {
				err := k8sClient.Get(ctx, typeNamespacedName, logstack)
				return apierrors.IsNotFound(err)

			}, timeout, interval).Should(BeTrue())
		})

		It("should self-heal out-of-band drift on owned Deployment and configMap", func() {
			By("Creating LogStack and converging initial resource")
			initialStack := &observabilityv1alpha1.LogStack{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: resourceNamespace,
				},
				Spec: observabilityv1alpha1.LogStackSpec{
					Replicas:       2,
					Image:          "nginx:alpine",
					RetentionHours: 48,
				},
			}
			Expect(k8sClient.Create(ctx, initialStack)).To(Succeed())

			reconciler := &LogStackReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()} // create finalizer
			_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())
			_, err = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName}) // deployment && configmap
			Expect(err).NotTo(HaveOccurred())

			By("Simulation manual drift on Deployment replicas and container image")
			dep := &appsv1.Deployment{}
			depKey := types.NamespacedName{Name: manifests.DeploymentName(resourceName), Namespace: resourceNamespace}
			Expect(k8sClient.Get(ctx, depKey, dep)).To(Succeed())

			driftReplicas := int32(5)
			dep.Spec.Replicas = &driftReplicas
			dep.Spec.Template.Spec.Containers[0].Image = "nginx:latest"
			Expect(k8sClient.Update(ctx, dep)).To(Succeed())

			By("Running reconcile by heal drift back to LogStack.Spec")
			_, err = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Get(ctx, depKey, dep)).To(Succeed())
			Expect(*dep.Spec.Replicas).To(BeEquivalentTo(2))
			Expect(dep.Spec.Template.Spec.Containers[0].Image).To(Equal("nginx:alpine"))
		})

		It("should transition Phase and Conditions Pending, Degraded, Running etc.", func() {
			By("Creating LogStack with 2 replicas")
			initialStack := &observabilityv1alpha1.LogStack{
				ObjectMeta: metav1.ObjectMeta{
					Name:      resourceName,
					Namespace: resourceNamespace,
				},
				Spec: observabilityv1alpha1.LogStackSpec{
					Replicas:       2,
					Image:          "nginx:alpine",
					RetentionHours: 24,
				},
			}
			Expect(k8sClient.Create(ctx, initialStack)).To(Succeed())
			//Expect(initialStack.Spec.Replicas).To(BeEquivalentTo(int32(2)))

			reconciler := &LogStackReconciler{Client: k8sClient, Scheme: k8sClient.Scheme()}
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			_, _ = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})

			By("Verifying that the LogStack phase is Pending")
			Expect(k8sClient.Get(ctx, typeNamespacedName, initialStack)).To(Succeed())
			Expect(initialStack.Status.Phase).To(Equal(observabilityv1alpha1.LogStackPhasePending))

			By("Simulation 1/2 pods ready -> degraded")
			dep := &appsv1.Deployment{}
			depKey := types.NamespacedName{Name: manifests.DeploymentName(resourceName), Namespace: resourceNamespace}
			Expect(k8sClient.Get(ctx, depKey, dep)).To(Succeed())
			dep.Status.Replicas = 2
			dep.Status.ReadyReplicas = 1
			Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())

			_, err := reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Get(ctx, typeNamespacedName, initialStack)).To(Succeed())
			Expect(initialStack.Status.Phase).To(Equal(observabilityv1alpha1.LogStackPhaseDegraded))

			By("Simulation 2/2 pods ready -> running")
			Expect(k8sClient.Get(ctx, depKey, dep)).To(Succeed())
			dep.Status.Replicas = 2
			dep.Status.ReadyReplicas = 2
			Expect(k8sClient.Status().Update(ctx, dep)).To(Succeed())

			_, err = reconciler.Reconcile(ctx, reconcile.Request{NamespacedName: typeNamespacedName})
			Expect(err).NotTo(HaveOccurred())

			Expect(k8sClient.Get(ctx, typeNamespacedName, initialStack)).To(Succeed())
			Expect(initialStack.Status.Phase).To(Equal(observabilityv1alpha1.LogStackPhaseRunning))
			Expect(initialStack.Status.ReadyReplicas).To(BeEquivalentTo(2))
		})
	})
})
