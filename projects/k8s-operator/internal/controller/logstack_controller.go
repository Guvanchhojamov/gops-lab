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
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"time"

	observabilityv1alpha1 "gops-lab/projects/k8s-operator/api/v1alpha1"
)

const logStackFinalizer = "observability.gops.io/finalizer"

// LogStackReconciler reconciles a LogStack object
type LogStackReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// RBAC markers read by controller-gen to generate ClusterRole permissions:
// +kubebuilder:rbac:groups=observability.gops.io,resources=logstacks,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=observability.gops.io,resources=logstacks/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=observability.gops.io,resources=logstacks/finalizers,verbs=update
// +kubebuilder:rbac:groups=apps,resources=deployments,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=configmaps,verbs=get;list;watch;create;update;patch;delete

func (r *LogStackReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logf.FromContext(ctx)
	// Fetch custom resource from Informer cache
	var stack observabilityv1alpha1.LogStack
	if err := r.Get(ctx, req.NamespacedName, &stack); err != nil {
		if apierrors.IsNotFound(err) {
			logger.Info("LogStack resource not found. Ignoring since object must be deleted")
			return ctrl.Result{}, nil
		}
		logger.Error(err, "Failed to get LogStack")
		return ctrl.Result{}, err
	}
	// Deletion lifecycle via finalizer
	if !stack.DeletionTimestamp.IsZero() {
		if controllerutil.ContainsFinalizer(&stack, logStackFinalizer) {
			if err := r.reconcileDeletion(ctx, &stack); err != nil {
				logger.Error(err, "Failed to to run finalizer for cleanup")
				return ctrl.Result{}, err
			}
			// Remove finalizer so Kubernetes can complete object deletion.
			controllerutil.RemoveFinalizer(&stack, logStackFinalizer)
			if err := r.Update(ctx, &stack); err != nil {
				logger.Error(err, "Failed to remove finalizer for cleanup")
				return ctrl.Result{}, err
			}
			logger.Info("Finalizer removed, LogStack deletion unlocked", "name", stack.Name)
		}
		return ctrl.Result{}, nil
	}

	// Ensure finalizer is registered on active resources
	if !controllerutil.ContainsFinalizer(&stack, logStackFinalizer) {
		controllerutil.AddFinalizer(&stack, logStackFinalizer)
		if err := r.Update(ctx, &stack); err != nil {
			logger.Error(err, "Failed to add finalizer for cleanup")
			return ctrl.Result{}, err
		}
		logger.Info("Registered Finalizer on LogStack", "name", stack.Name)
		return ctrl.Result{}, nil
	}

	// Reconcile configMap create if missing, update if drifted.
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{
			Name:      manifests.ConfigMapName(stack.Name),
			Namespace: stack.Namespace,
		},
	}
	op, err := controllerutil.CreateOrUpdate(ctx, r.Client, cm, func() error {
		manifests.MutateConfigMap(cm, &stack)
		return ctrl.SetControllerReference(&stack, cm, r.Scheme)
	})
	if err != nil {
		logger.Error(err, "Failed to mutate/reconcile ConfigMap")
		return ctrl.Result{}, err
	}

	if op != controllerutil.OperationResultNone {
		logger.Info("Reconciled ConfigMap", "operation", op, "name", cm.Name)
	}

	// Reconcile the deployment (create if missing, update drifted.)
	dep := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{
			Name:      manifests.DeploymentName(stack.Name),
			Namespace: stack.Namespace,
		},
	}

	op, err = controllerutil.CreateOrUpdate(ctx, r.Client, dep, func() error {
		manifests.MutateDeployment(dep, &stack)
		return ctrl.SetControllerReference(&stack, dep, r.Scheme)
	})
	if err != nil {
		logger.Error(err, "Failed to mutate/reconcile Deployment")
		return ctrl.Result{}, err
	}
	if op != controllerutil.OperationResultNone {
		logger.Info("Reconciled Deployment", "operation", op, "name", dep.Name)
	}

	// compute and update logstack.status subresource if changed.

	oldStatus := stack.Status.DeepCopy()

	newPhase := observabilityv1alpha1.LogStackPhasePending
	if stack.Spec.Replicas == dep.Status.ReadyReplicas && stack.Spec.Replicas > 0 {
		newPhase = observabilityv1alpha1.LogStackPhaseRunning
	} else if dep.Status.ReadyReplicas > 0 {
		newPhase = observabilityv1alpha1.LogStackPhaseDegraded
	}
	stack.Status.ReadyReplicas = dep.Status.ReadyReplicas
	stack.Status.Phase = newPhase

	isAvailable := stack.Spec.Replicas == dep.Status.AvailableReplicas
	isDegraded := dep.Status.AvailableReplicas > 0 && dep.Status.ReadyReplicas < stack.Spec.Replicas
	isProgressing := dep.Status.ReadyReplicas < stack.Spec.Replicas

	apimeta.SetStatusCondition(&stack.Status.Conditions, metav1.Condition{
		Type:    observabilityv1alpha1.ConditionTypeAvailable,
		Status:  boolToConditionStatus(isAvailable),
		Reason:  reasonForAvailable(isAvailable),
		Message: "All requested log-ingester replicas are available",
	})
	apimeta.SetStatusCondition(&stack.Status.Conditions, metav1.Condition{
		Type:    observabilityv1alpha1.ConditionTypeProgressing,
		Status:  boolToConditionStatus(isProgressing),
		Reason:  reasonForProgressing(isProgressing),
		Message: "LogStack deployment progressing",
	})
	apimeta.SetStatusCondition(&stack.Status.Conditions, metav1.Condition{
		Type:    observabilityv1alpha1.ConditionTypeDegraded,
		Status:  boolToConditionStatus(isDegraded),
		Reason:  reasonForDegraded(isDegraded),
		Message: "LogStack deployment degraded one or more replicas are unavailable",
	})

	if !equality.Semantic.DeepEqual(&stack.Status, oldStatus) {
		if err := r.Status().Update(ctx, &stack); err != nil {
			if apierrors.IsConflict(err) {
				return ctrl.Result{RequeueAfter: 150 * time.Millisecond}, nil
			}
			logger.Error(err, "Failed to update LogStack status")
			return ctrl.Result{}, err
		}
		logger.Info("Updated LogStack status", "status", stack.Status.Phase, "readyReplicas",
			stack.Status.ReadyReplicas)
	}
	return ctrl.Result{}, nil
}

func (r *LogStackReconciler) reconcileDeletion(ctx context.Context, stack *observabilityv1alpha1.LogStack) error {
	logger := logf.FromContext(ctx)
	logger.Info("Running finalizer cleanup: flushing log chunks and releasing external storage ",
		"name:", stack.Name, "retentionHours:", stack.Spec.RetentionHours)
	// owned configmap and deployment will be deleted kubernetes GC via ownReferences,
	// or we can delete it here if order is matters, or we want to decrease pressure to GC.
	return nil
}

// SetupWithManager wires watches: wake up Reconcile() whenever LogStack OR any owned Deploymet/ConfigMap.. changed.
func (r *LogStackReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&observabilityv1alpha1.LogStack{}).
		Owns(&appsv1.Deployment{}).
		Owns(&corev1.ConfigMap{}).
		Complete(r)
}

// helper functions for conditions.
func boolToConditionStatus(status bool) metav1.ConditionStatus {
	if status {
		return metav1.ConditionTrue
	}
	return metav1.ConditionFalse
}

func reasonForAvailable(available bool) string {
	if available {
		return observabilityv1alpha1.ReasonMinimumReplicasAvailable
	}
	return observabilityv1alpha1.ReasonMinimumReplicasUnavailable
}

func reasonForProgressing(progressing bool) string {
	if progressing {
		return observabilityv1alpha1.ReasonReplicasSetUpdated
	}
	return observabilityv1alpha1.ReasonNewReplicaSetAvailable
}

func reasonForDegraded(degraded bool) string {
	if degraded {
		return observabilityv1alpha1.ReasonPartialReplicasReady
	}
	return observabilityv1alpha1.ReasonHealthy
}
