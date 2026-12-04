package manifests

import (
	"fmt"
	observabilityv1alpha1 "gops-lab/projects/k8s-operator/api/v1alpha1"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func LabelsForLogStack(name string) map[string]string {
	return map[string]string{
		"app.kubernetes.io/name":       "logstack",
		"app.kubernetes.io/version":    "v1",
		"app.kubernetes.io/instance":   name,
		"app.kubernetes.io/managed-by": "k8s-operator",
	}
}

func ConfigMapName(stackName string) string {
	return fmt.Sprintf("%s-config", stackName)
}

func DeploymentName(stackName string) string {
	return fmt.Sprintf("%s-ingester", stackName)
}

func MutateConfigMap(cm *corev1.ConfigMap, stack *observabilityv1alpha1.LogStack) {
	cm.Labels = LabelsForLogStack(stack.Name)
	if cm.Data == nil {
		cm.Data = map[string]string{}
	}
	cm.Data["logi-config.yaml"] = fmt.Sprintf(`auth_enabled: false
limits_config:
  retention_period: %dh
storage_config:
  filesystem:
    directory: /tmp/logi/chunks
`, stack.Spec.RetentionHours)
}

func MutateDeployment(dep *appsv1.Deployment, stack *observabilityv1alpha1.LogStack) {
	labels := LabelsForLogStack(stack.Name)
	dep.Labels = labels

	replicas := stack.Spec.Replicas
	if replicas == 0 {
		replicas = 1
	}
	dep.Spec.Replicas = &replicas

	image := stack.Spec.Image
	if image == "" {
		image = "nginx:alpine"
	}

	dep.Spec.Selector = &metav1.LabelSelector{
		MatchLabels: labels,
	}

	dep.Spec.Template.ObjectMeta.Labels = labels
	dep.Spec.Template.Spec.Containers = []corev1.Container{
		{
			Name:  "ingester",
			Image: image,
			Ports: []corev1.ContainerPort{
				{
					Name:          "http",
					ContainerPort: 80,
				},
			},
			VolumeMounts: []corev1.VolumeMount{
				{
					Name:      "config",
					MountPath: "/etc/logi",
				},
			},
		},
	}
	dep.Spec.Template.Spec.Volumes = []corev1.Volume{
		{
			Name: "config",
			VolumeSource: corev1.VolumeSource{
				ConfigMap: &corev1.ConfigMapVolumeSource{
					LocalObjectReference: corev1.LocalObjectReference{
						Name: ConfigMapName(stack.Name),
					},
				},
			},
		},
	}

}
